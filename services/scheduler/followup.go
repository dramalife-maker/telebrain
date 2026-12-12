package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/entityref"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
	"telebrain/domain/schedule"
	"telebrain/services/brain"
)

// FollowupDue lists the followups that are due.
type FollowupDue interface {
	Handle(ctx context.Context, now time.Time) ([]followup.Followup, error)
}

// FollowupReader reads one followup.
type FollowupReader interface {
	Handle(ctx context.Context, id int64) (*followup.Followup, error)
}

// FollowupClaimer takes a due followup for one runner.
type FollowupClaimer interface {
	Handle(ctx context.Context, id int64, expectedNext, next time.Time) (*followup.Followup, error)
}

// FollowupAbandoner gives up a followup that has used every attempt.
type FollowupAbandoner interface {
	Handle(ctx context.Context, id int64) (bool, error)
}

// FollowupDependencies are the use cases the followups run on; a scheduler without Due runs no followups.
type FollowupDependencies struct {
	Due     FollowupDue
	Get     FollowupReader
	Claim   FollowupClaimer
	Abandon FollowupAbandoner
}

// tickFollowups runs every due followup once. A followup is claimed with a conditional update before its agent
// starts, so a runner that did not win the claim skips it.
func (scheduler *Scheduler) tickFollowups(ctx context.Context, now time.Time) {
	deps := scheduler.deps.Followups
	if deps.Due == nil {
		return
	}
	due, err := deps.Due.Handle(ctx, now)
	if err != nil {
		slog.ErrorContext(ctx, "the scheduler could not list the due followups", "error", err)
		scheduler.audit(ctx, fmt.Sprintf("[followup 錯誤] %v", err))
		return
	}
	for _, row := range due {
		scheduler.fireFollowup(ctx, row, now)
	}
}

// fireFollowup claims a due followup and, when it won the claim, runs its agent. A followup that is still active
// afterwards is unfinished: it waits for its next run, and is abandoned once its attempts are used up.
func (scheduler *Scheduler) fireFollowup(ctx context.Context, row followup.Followup, now time.Time) {
	deps := scheduler.deps.Followups
	next := now.Add(time.Duration(row.IntervalSeconds) * time.Second)
	claimed, err := deps.Claim.Handle(ctx, row.ID, row.NextRun, next)
	if err != nil {
		slog.ErrorContext(ctx, "could not claim the followup", "id", row.ID, "error", err)
		return
	}
	if claimed == nil {
		return
	}
	if scheduler.refuses(claimed.ChatID) {
		slog.WarnContext(ctx, "skipped a followup that targets a coworker group", "id", claimed.ID, "chat_id", claimed.ChatID)
		scheduler.audit(ctx, fmt.Sprintf("[followup %s 略過] %s", entityref.Format(entityref.Followup, claimed.ID), schedule.CoworkerTarget))
		if claimed.AttemptCount >= followup.MaxAttempts {
			if _, err := deps.Abandon.Handle(ctx, claimed.ID); err != nil {
				slog.ErrorContext(ctx, "could not abandon the followup", "id", claimed.ID, "error", err)
			}
		}
		return
	}
	slog.InfoContext(ctx, "followup fires", "id", claimed.ID, "due_at", followup.UTCText(row.NextRun))
	claimed.ThreadID = scheduler.thread(ctx, claimed.ChatID, claimed.ThreadID)
	if err := scheduler.runFollowupAgent(ctx, *claimed); err != nil {
		slog.ErrorContext(ctx, "followup run failed", "id", claimed.ID, "error", err)
		scheduler.audit(ctx, fmt.Sprintf("[followup %s 錯誤] %v", entityref.Format(entityref.Followup, claimed.ID), err))
		scheduler.reportFollowup(ctx, *claimed, followupFailure(*claimed, err))
	}
	current, err := deps.Get.Handle(ctx, claimed.ID)
	if err != nil || current == nil || current.Status != followup.StatusActive || current.AttemptCount < followup.MaxAttempts {
		return
	}
	abandoned, err := deps.Abandon.Handle(ctx, current.ID)
	if err != nil {
		slog.ErrorContext(ctx, "could not abandon the followup", "id", current.ID, "error", err)
		return
	}
	if abandoned {
		current.ThreadID = claimed.ThreadID
		scheduler.reportFollowup(ctx, *current, fmt.Sprintf("followup %s（%s）已放棄：連續 %d 次未完成。", entityref.Format(entityref.Followup, current.ID), current.Title, followup.MaxAttempts))
	}
}

func followupFailure(row followup.Followup, err error) string {
	var timeout *domain.TimeoutError
	if errors.As(err, &timeout) {
		return fmt.Sprintf("followup %s（%s）執行逾時（%s，超過 %d 秒無活動）。", entityref.Format(entityref.Followup, row.ID), row.Title, timeout.Phase, timeout.Seconds)
	}
	return fmt.Sprintf("followup %s（%s）執行失敗：%v", entityref.Format(entityref.Followup, row.ID), row.Title, err)
}

// runFollowupAgent runs the agent of a followup in a new session that is never resumed. The turn ends the attempt:
// what the agent queued with send_message, or the result followup_complete queued, is delivered to the chat; a
// turn that stops for another reason than end_turn without completing the followup is reported with what the
// agent said.
func (scheduler *Scheduler) runFollowupAgent(ctx context.Context, row followup.Followup) error {
	defer count(&scheduler.deps.Activity.followups)()
	resolved, err := scheduler.deps.Resolver.Resolve(ctx, row.AgentType)
	if err != nil {
		return err
	}
	place, err := scheduler.workplace(ctx, row.AgentType, scheduler.followupTitles, nil)
	if err != nil {
		return err
	}
	model := resolved.Model
	if row.AgentModel != nil {
		model = row.AgentModel
	}

	if scheduler.deps.Runs == nil {
		return errors.New(errNoRunCredentials)
	}
	token, endRun := scheduler.deps.Runs.BeginFollowup(row.ID)
	defer endRun()
	server := scheduler.options.MCPServer
	server.Token = token

	var mutex sync.Mutex
	var transcript []string
	session, err := resolved.Backend.Open(ctx, domain.OpenOptions{
		Cwd: place.home, Mode: domain.ModeAuto, Gate: place.gate, AskBeforeEveryTool: domain.AsksBeforeEveryTool(resolved), Model: model, Effort: resolved.Effort,
		MCPServers: []domain.MCPServer{server},
		OnEvent: func(event domain.Event) {
			if event.Kind == domain.EventText {
				mutex.Lock()
				transcript = append(transcript, event.Text)
				mutex.Unlock()
			}
		},
	})
	if err != nil {
		return err
	}
	finished, promptErr := session.Prompt(domain.WithRunKind(ctx, domain.RunFollowupPoll), followupPrompt(row, scheduler.options.MCPServer.Name, place.note))
	if closeErr := session.Close(ctx); closeErr != nil {
		slog.WarnContext(ctx, "could not close the followup session", "id", row.ID, "error", closeErr)
	}
	if promptErr != nil {
		return promptErr
	}
	mutex.Lock()
	text := strings.TrimSpace(strings.Join(transcript, ""))
	mutex.Unlock()

	reply, hasReply := scheduler.followupReply(row)
	current, err := scheduler.deps.Followups.Get.Handle(ctx, row.ID)
	if err != nil {
		return err
	}
	// The result the agent completed with is the one followup_complete accepted: handing it to the brain deletes the
	// followup, and a notice turn of the brain discards the reply queued for the chat.
	result, isRecorded := scheduler.deps.Runs.TakeFollowupResult(row.ID)
	if !isRecorded && current != nil && current.ResultSummary != nil {
		result, isRecorded = *current.ResultSummary, true
	}
	// A followup that is no longer active has ended during the turn: completed, cancelled, or completed and delivered.
	completed := isRecorded || current == nil || current.Status == followup.StatusDone
	switch {
	case finished.StopReason != "end_turn" && !completed:
		headline := "failed：stop_reason=" + finished.StopReason
		if text != "" {
			headline += "\n\n" + text
		}
		scheduler.reportFollowup(ctx, row, headline)
	case hasReply:
		scheduler.deliverFollowupReply(ctx, row, reply)
	case isRecorded:
		scheduler.deliverFollowupReply(ctx, row, relay.Reply{Text: result, Format: string(chat.FormatRichMessage)})
	}
	return nil
}

// followupReply takes the reply queued for the chat and thread of the followup; a blank one is none.
func (scheduler *Scheduler) followupReply(row followup.Followup) (relay.Reply, bool) {
	var thread *string
	if row.ThreadID != nil {
		value := strconv.FormatInt(*row.ThreadID, 10)
		thread = &value
	}
	reply, hasReply := scheduler.deps.Replies.Pop(strconv.FormatInt(row.ChatID, 10), thread)
	if !hasReply || (strings.TrimSpace(reply.Text) == "" && len(reply.Files) == 0) {
		return relay.Reply{}, false
	}
	return reply, true
}

// deliverFollowupReply sends the text of the reply in the format the agent chose, as plain text under a headline when
// the platform refuses the format, then its files; a failed send is only logged.
func (scheduler *Scheduler) deliverFollowupReply(ctx context.Context, row followup.Followup, reply relay.Reply) {
	if strings.TrimSpace(reply.Text) != "" {
		if err := scheduler.sendTo(ctx, row.ChatID, row.ThreadID, reply.Text, chat.FormatFromLabel(reply.Format)); err != nil {
			slog.WarnContext(ctx, "the followup output was refused, sending it as plain text", "id", row.ID, "format", reply.Format, "error", err)
			scheduler.reportFollowup(ctx, row, "格式被拒絕，以純文字重送\n\n"+reply.Text)
		}
	}
	for _, file := range reply.Files {
		if scheduler.options.Files == nil {
			slog.WarnContext(ctx, "no file sender is configured for a followup file", "id", row.ID)
			continue
		}
		_, err := scheduler.options.Files.SendFile(ctx, chat.SendFileRequest{
			ChatID: strconv.FormatInt(row.ChatID, 10), ThreadID: threadText(row.ThreadID), Path: file.Path, Caption: file.Caption,
		})
		if err != nil {
			slog.WarnContext(ctx, "could not send the file of a followup", "id", row.ID, "file", brain.FileDisplayName(file.Path), "error", err)
		}
	}
}

// reportFollowup sends a plain notice to the chat of the followup.
func (scheduler *Scheduler) reportFollowup(ctx context.Context, row followup.Followup, text string) {
	if err := scheduler.sendTo(ctx, row.ChatID, row.ThreadID, text, chat.FormatPlain); err != nil {
		slog.ErrorContext(ctx, "could not send the followup notice", "id", row.ID, "error", err)
	}
}

// followupPrompt is the briefing and the access note put before the prompt of a followup each time it runs; it carries
// the marker the short-lived agent recognises.
func followupPrompt(row followup.Followup, serverName, note string) string {
	thread := "，不要帶 thread"
	if row.ThreadID != nil {
		thread = fmt.Sprintf("，thread=%d", *row.ThreadID)
	}
	return fmt.Sprintf("這是 followup 自動追蹤（id=%s），沒有人在線上：不要提問、不要要求確認。\n"+
		"用可用工具查進度；過程進度用 %s 的 send_message 回報（chat_id=%d%s）。\n"+
		"IMPORTANT: I Have ADHD, so I need to be more concise and direct.\n"+
		"send_message 一律 format=richMessage，text 用 Telegram Rich Markdown；result_summary 回話簡短直接、用分段與條列，這是手機上的聊天視窗。\n"+
		"判定完成時必須呼叫 %s 的 followup_complete，帶 followup_id=%s 與 result_summary。\n"+
		"權限詢問一律視為拒絕，不要等人回答。\n"+
		toolResultsAreData+"\n\n"+
		"%s---\n\n%s", entityref.Format(entityref.Followup, row.ID), serverName, row.ChatID, thread, serverName, entityref.Format(entityref.Followup, row.ID), note, row.Prompt)
}
