package brain

import (
	"context"
	"log/slog"
	"strconv"

	domain "telebrain/domain/agent"
	"telebrain/domain/chat"
	"telebrain/domain/heartbeat"
	"telebrain/domain/hometopic"
	"telebrain/domain/relay"
)

// heartbeatPreamble opens a heartbeat run: what the run is and its silent exit. The prompt of the turn does not say
// them again.
const heartbeatPreamble = "這是心跳檢查，不是使用者訊息；不要推測或重做先前對話中的舊任務。沒有要提醒的事就只回 HEARTBEAT_OK。"

// briefingPreamble opens the run of the daily briefing, which is always sent.
const briefingPreamble = "這是心跳的每日簡報，不是使用者訊息；不要推測或重做先前對話中的舊任務。這則一定要寫出簡報送出，不要回 HEARTBEAT_OK。"

// RunHeartbeat runs one heartbeat in a session of its own, opened for this run and closed after it, and sends what it
// says to the main conversation unless it is HEARTBEAT_OK or nothing at all. It does not touch the session of the
// conversation. A run that comes while one is not finished is skipped. A failure is only logged. The briefing run has its
// own opening and tools.
func (brain *Brain) RunHeartbeat(ctx context.Context, turn heartbeat.Turn) heartbeat.Outcome {
	if !brain.beating.TryLock() {
		slog.InfoContext(ctx, "heartbeat skipped, the previous one is still running")
		return heartbeat.Busy
	}
	defer brain.beating.Unlock()
	chatID, threadID := brain.homeConversation()
	reply, err := brain.heartbeatReply(ctx, chatID, turn)
	if err != nil {
		slog.ErrorContext(ctx, "heartbeat turn failed", "chat_id", chatID, "error", err)
		return heartbeat.Failed
	}
	if (reply.text == noReplyFallback && len(reply.files) == 0) || heartbeat.IsSilentReply(reply.text, len(reply.files) > 0) {
		return heartbeat.Silent
	}
	return brain.deliverHeartbeat(ctx, chatID, threadID, reply)
}

// homeConversation is the conversation the heartbeat reports to.
func (brain *Brain) homeConversation() (chatID string, threadID *string) {
	chatID = strconv.FormatInt(brain.options.GroupID, 10)
	if brain.options.HomeThreadID != nil {
		thread := strconv.FormatInt(*brain.options.HomeThreadID, 10)
		threadID = &thread
	}
	return chatID, threadID
}

// heartbeatReply opens the session of a heartbeat run with the agent of the brain, prompts it once and closes it. The
// reply is what the agent queued with send_message, else what it streamed.
func (brain *Brain) heartbeatReply(ctx context.Context, chatID string, turn heartbeat.Turn) (resolvedReply, error) {
	agentName := brain.options.Brain.Agent
	resolved, err := brain.options.Resolver.Resolve(ctx, agentName)
	if err != nil {
		return resolvedReply{}, err
	}
	home, err := brain.options.Home(agentName)
	if err != nil {
		return resolvedReply{}, err
	}
	preamble := heartbeatPreamble
	if turn.Briefing {
		preamble = briefingPreamble
	}
	servers, gate, note, end := brain.options.MCPServers, brain.options.Gate, "", func() {}
	if brain.options.HeartbeatAccess != nil {
		servers, gate, note, end = brain.options.HeartbeatAccess(ctx, agentName, home, turn.Briefing)
	}
	defer end()
	active := &slot{cwd: home, isStreaming: true}
	opened, err := resolved.Backend.Open(ctx, domain.OpenOptions{
		Cwd: home, Mode: domain.ModeAuto, Gate: gate, AskBeforeEveryTool: domain.AsksBeforeEveryTool(resolved),
		Model: resolved.Model, Effort: resolved.Effort, MCPServers: servers,
		OnEvent: func(event domain.Event) { active.onEvent(context.WithoutCancel(ctx), event) },
	})
	if err != nil {
		return resolvedReply{}, err
	}
	replyThread := relay.HeartbeatThread
	// what a former run queued and never delivered is not the reply of this one
	brain.options.Replies.Pop(chatID, &replyThread)
	prompt := Tag(chat.IncomingMessage{ConversationID: chatID, ThreadID: &replyThread}) + preamble + "\n\n" + note + turn.Prompt
	_, promptErr := opened.Prompt(domain.WithRunKind(ctx, domain.RunHeartbeat), prompt)
	if err := opened.Close(context.WithoutCancel(ctx)); err != nil {
		slog.WarnContext(ctx, "could not close the heartbeat session", "error", err)
	}
	if promptErr != nil {
		return resolvedReply{}, promptErr
	}
	return brain.takeReply(chatID, &replyThread, active), nil
}

// deliverHeartbeat sends the reply and then its files to the main conversation; Failed when the text could not be sent,
// PartlyDelivered when the text was sent and a file was not.
func (brain *Brain) deliverHeartbeat(ctx context.Context, chatID string, threadID *string, reply resolvedReply) heartbeat.Outcome {
	ctx = hometopic.To(ctx, hometopic.Todos)
	messenger := brain.options.Messenger
	text := reply.text
	if reply.format != chat.FormatRichMessage {
		text = Fit(text, messenger.MaxMessageLength())
	}
	outcome, fileOutcome := heartbeat.Delivered, heartbeat.PartlyDelivered
	if _, err := messenger.Send(ctx, chat.SendRequest{ChatID: chatID, ThreadID: threadID, Text: text, Format: reply.format}); err != nil {
		slog.ErrorContext(ctx, "heartbeat could not send its reply", "error", err)
		outcome, fileOutcome = heartbeat.Failed, heartbeat.Failed
	} else {
		brain.noteReminder(reply.text)
	}
	for _, file := range reply.files {
		err := errNoFileSender
		if brain.options.Files != nil {
			_, err = brain.options.Files.SendFile(ctx, chat.SendFileRequest{ChatID: chatID, ThreadID: threadID, Path: file.Path, Caption: file.Caption})
		}
		if err != nil {
			slog.ErrorContext(ctx, "heartbeat could not send a file", "file", FileDisplayName(file.Path), "error", err)
			outcome = fileOutcome
		}
	}
	return outcome
}
