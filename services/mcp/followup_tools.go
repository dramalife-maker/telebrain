package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"

	followupcommand "telebrain/application/followup/command"
	followupquery "telebrain/application/followup/query"
	"telebrain/domain/entityref"
	"telebrain/domain/followup"
	"telebrain/domain/relay"
)

// FollowupTools are the followup_* tools. Every method answers with the text the brain reads, errors included.
type FollowupTools struct {
	create   *followupcommand.CreateFollowup
	list     *followupquery.ListFollowups
	cancel   *followupcommand.CancelFollowup
	complete *followupcommand.CompleteFollowup
	threads  ThreadResolver
	// runID is the followup a short-lived agent session works on; 0 for the resident brain.
	runID int64
	// onResult, when set, is told the result a followup_complete of the run accepted.
	onResult func(id int64, summary string)
	// adviceID is the advice a discussion turn discusses; 0 for any other session.
	adviceID int64
}

// NewFollowupTools creates the tools; threads may be nil.
func NewFollowupTools(
	create *followupcommand.CreateFollowup,
	list *followupquery.ListFollowups,
	cancel *followupcommand.CancelFollowup,
	complete *followupcommand.CompleteFollowup,
	threads ThreadResolver,
) *FollowupTools {
	return &FollowupTools{create: create, list: list, cancel: cancel, complete: complete, threads: threads}
}

// FollowupAddArguments are the arguments of followup_add.
type FollowupAddArguments struct {
	Title           string      `json:"title"`
	Prompt          string      `json:"prompt"`
	ChatID          FlexibleID  `json:"chat_id"`
	AgentType       string      `json:"agent_type"`
	ThreadID        *FlexibleID `json:"message_thread_id"`
	IntervalSeconds *int64      `json:"interval_seconds"`
	AgentModel      *string     `json:"agent_model"`
}

// FollowupIDArguments are the arguments of followup_cancel.
type FollowupIDArguments struct {
	FollowupID int64 `json:"followup_id"`
}

// FollowupCompleteArguments are the arguments of followup_complete.
type FollowupCompleteArguments struct {
	FollowupID    int64  `json:"followup_id"`
	ResultSummary string `json:"result_summary"`
}

// followupFailure is the text of a failed call: a rejected input is shown as it is.
func followupFailure(err error) string {
	var rule *followup.RuleError
	if errors.As(err, &rule) {
		return errorPrefix + rule.Message
	}
	return errorPrefix + err.Error()
}

// Add creates a followup. A thread the caller left out is filled with the only topic of the chat that has a session;
// a thread the caller named is kept.
func (tools *FollowupTools) Add(ctx context.Context, arguments FollowupAddArguments) string {
	input := followupcommand.NewInput{
		Title: arguments.Title, Prompt: arguments.Prompt, ChatID: string(arguments.ChatID), ThreadID: identifierText(arguments.ThreadID),
		AgentType: arguments.AgentType, AgentModel: arguments.AgentModel, IntervalSeconds: arguments.IntervalSeconds,
	}
	if tools.adviceID != 0 {
		advice := tools.adviceID
		input.AdviceID = &advice
		// the message tag of a discussion turn names the thread its replies are queued under, which is no topic
		if input.ThreadID != nil && strings.TrimSpace(*input.ThreadID) == relay.AdviceThread(advice) {
			input.ThreadID = nil
		}
	}
	if input.ThreadID == nil && tools.threads != nil {
		if thread, found := tools.threads.SoleThread(ctx, strings.TrimSpace(input.ChatID)); found {
			input.ThreadID = &thread
		}
	}
	row, err := tools.create.Handle(ctx, input)
	if err != nil {
		return followupFailure(err)
	}
	return fmt.Sprintf("已建立 followup %s。\n%s", entityref.Format(entityref.Followup, row.ID), followup.Line(row, false))
}

// List shows up to 50 followups, one line each with the prompt cut to 60 characters.
func (tools *FollowupTools) List(ctx context.Context) string {
	rows, err := tools.list.Handle(ctx, followup.ListLimit)
	if err != nil {
		return followupFailure(err)
	}
	if len(rows) == 0 {
		return "目前沒有 followup。"
	}
	lines := make([]string, len(rows))
	for index, row := range rows {
		lines[index] = followup.Line(row, true)
	}
	return strings.Join(lines, "\n")
}

// Cancel stops an active followup.
func (tools *FollowupTools) Cancel(ctx context.Context, arguments FollowupIDArguments) string {
	cancelled, err := tools.cancel.Handle(ctx, arguments.FollowupID)
	switch {
	case err != nil:
		return followupFailure(err)
	case !cancelled:
		return fmt.Sprintf("錯誤：找不到可取消的 followup %s。", entityref.Format(entityref.Followup, arguments.FollowupID))
	}
	return fmt.Sprintf("followup %s 已取消。", entityref.Format(entityref.Followup, arguments.FollowupID))
}

// forRun is the tools as the short-lived agent of followup id sees them: followup_complete finishes that followup only.
func (tools *FollowupTools) forRun(id int64, onResult func(id int64, summary string)) *FollowupTools {
	if tools == nil {
		return nil
	}
	bound := *tools
	bound.runID, bound.onResult = id, onResult
	return &bound
}

// forAdvice is the tools as a turn discussing advice id sees them: a followup it creates reports back to that discussion.
func (tools *FollowupTools) forAdvice(id int64) *FollowupTools {
	if tools == nil {
		return nil
	}
	bound := *tools
	bound.adviceID = id
	return &bound
}

// Complete finishes the followup the session runs for with its final result. Only the short-lived agent of a followup
// can finish a followup, and only its own; the resident brain and the agent of another followup are refused.
func (tools *FollowupTools) Complete(ctx context.Context, arguments FollowupCompleteArguments) string {
	switch {
	case tools.runID == 0:
		return "錯誤：followup_complete 只給 followup 的執行 agent 使用。"
	case arguments.FollowupID != tools.runID:
		return fmt.Sprintf("錯誤：followup %s 不是這次執行的 followup（%s）。", entityref.Format(entityref.Followup, arguments.FollowupID), entityref.Format(entityref.Followup, tools.runID))
	}
	row, err := tools.complete.Handle(ctx, arguments.FollowupID, arguments.ResultSummary)
	switch {
	case err != nil:
		return followupFailure(err)
	case row == nil:
		return fmt.Sprintf("錯誤：找不到可完成的 active followup %s。", entityref.Format(entityref.Followup, arguments.FollowupID))
	}
	if tools.onResult != nil && row.ResultSummary != nil {
		tools.onResult(row.ID, *row.ResultSummary)
	}
	return fmt.Sprintf("followup %s 已完成。\n%s", entityref.Format(entityref.Followup, row.ID), followup.Line(*row, false))
}
