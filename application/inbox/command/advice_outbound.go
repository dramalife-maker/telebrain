package command

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

// SendAdviceInput is a message the owner confirmed to send for an advice. Kind is inbox.OutboundDraft or
// inbox.OutboundQuestion; QuestionIndex counts from 0 and only a question carries it. IdempotencyKey may be empty.
type SendAdviceInput struct {
	AdviceID       int64
	Text           string
	Kind           string
	QuestionIndex  *int
	IdempotencyKey string
}

// SendAdviceOutbound sends the text the owner confirmed from the owner's Telegram account to the source of an advice, as a
// reply to the counterpart's latest message, and records every attempt. A send moves the next reminder of a tracked
// advice to at least inbox.TrackRemindInterval past it.
type SendAdviceOutbound struct {
	advice   inbox.AdviceRepository
	outbound inbox.OutboundRepository
	sender   userclient.Sender
	now      func() time.Time
}

// NewSendAdviceOutbound creates the command.
func NewSendAdviceOutbound(advice inbox.AdviceRepository, outbound inbox.OutboundRepository, sender userclient.Sender, now func() time.Time) *SendAdviceOutbound {
	return &SendAdviceOutbound{advice: advice, outbound: outbound, sender: sender, now: now}
}

// Handle sends once and returns the Telegram message id. The errors are inbox.ErrSendKey,
// inbox.ErrSendKind, inbox.ErrSendText, inbox.ErrSendPlaceholder, inbox.ErrAdviceNotFound, inbox.ErrAdviceInvalidState,
// inbox.ErrSendInProgress, *userclient.FloodWaitError, *userclient.PeerFloodError, userclient.ErrNotConnected,
// inbox.ErrSendFailed and database errors. A repeated idempotency key answers what its first request answered.
func (command *SendAdviceOutbound) Handle(ctx context.Context, input SendAdviceInput) (int64, error) {
	if utf8.RuneCountInString(input.IdempotencyKey) > inbox.MaxIdempotencyKeyChars {
		return 0, inbox.ErrSendKey
	}
	if input.IdempotencyKey != "" {
		earlier, err := command.outbound.FindByKey(ctx, input.IdempotencyKey)
		if err != nil || earlier != nil {
			return replay(earlier, err)
		}
	}
	text := strings.TrimSpace(input.Text)
	switch {
	case input.Kind != inbox.OutboundDraft && input.Kind != inbox.OutboundQuestion:
		return 0, inbox.ErrSendKind
	case text == "" || utf8.RuneCountInString(text) > inbox.MaxOutboundChars:
		return 0, inbox.ErrSendText
	case strings.Contains(text, inbox.PlaceholderMark):
		return 0, inbox.ErrSendPlaceholder
	}
	batch, err := command.advice.Get(ctx, input.AdviceID)
	if err != nil {
		return 0, err
	}
	if !batch.Open() {
		return 0, inbox.ErrAdviceInvalidState
	}
	if input.QuestionIndex != nil && (input.Kind != inbox.OutboundQuestion || *input.QuestionIndex < 0 || *input.QuestionIndex >= len(questionsOf(batch.ResultJSON))) {
		return 0, inbox.ErrSendKind
	}
	return command.deliver(ctx, batch, text, input)
}

// deliver records the send as pending, sends it and records the outcome.
func (command *SendAdviceOutbound) deliver(ctx context.Context, batch inbox.AdviceBatch, text string, input SendAdviceInput) (int64, error) {
	var replyTo *int64
	source, owned, err := command.advice.LatestOwnedInbound(ctx, batch.ID)
	if err != nil {
		return 0, err
	}
	if owned {
		replyTo = &source.MessageID
	}
	id, earlier, err := command.outbound.Begin(ctx, inbox.NewOutbound{
		AdviceID: batch.ID, Origin: inbox.OutboundManual, Kind: input.Kind, Text: text, ChatID: batch.SourceChatID,
		ThreadKey: batch.SourceThreadKey, ReplyToMessageID: replyTo, IdempotencyKey: input.IdempotencyKey,
	}, command.now())
	if err != nil || earlier != nil {
		return replay(earlier, err)
	}
	topic, err := topicOf(batch.SourceThreadKey)
	if err != nil {
		return 0, command.fail(ctx, id, err)
	}
	var reply int64
	if replyTo != nil {
		reply = *replyTo
	}
	messageID, err := command.sender.SendText(context.WithoutCancel(ctx), batch.SourceChatID, topic, reply, text)
	if err != nil {
		return 0, command.fail(ctx, id, err)
	}
	if err := command.outbound.MarkSent(ctx, id, messageID); err != nil {
		slog.ErrorContext(ctx, "could not record a sent advice message", "advice", batch.ID, "outbound", id, "error", err)
	}
	// a tracked advice is not asked about again until the other party had the time to answer
	sent := command.now()
	if err := command.advice.PostponeTrackRemind(context.WithoutCancel(ctx), batch.ID, sent.Add(inbox.TrackRemindInterval), sent); err != nil {
		slog.WarnContext(ctx, "inbox advice tracking reminder could not be moved after a send", "advice", batch.ID, "error", err)
	}
	return messageID, nil
}

// topicOf is the forum topic a thread key names, nil outside topics.
func topicOf(threadKey string) (*int, error) {
	if threadKey == "" {
		return nil, nil
	}
	topic, err := strconv.Atoi(threadKey)
	if err != nil {
		return nil, fmt.Errorf("thread key is not a topic id: %w", err)
	}
	return &topic, nil
}

// fail records the failed send by its code and returns the error the caller answers with. The log names the advice and
// the code, never the text.
func (command *SendAdviceOutbound) fail(ctx context.Context, id int64, cause error) error {
	code, answer := inbox.OutboundCodeSendFailed, inbox.ErrSendFailed
	var wait *userclient.FloodWaitError
	var flood *userclient.PeerFloodError
	switch {
	case errors.As(cause, &wait):
		code, answer = inbox.OutboundCodeFloodWait+strconv.Itoa(wait.Seconds), cause
	case errors.As(cause, &flood):
		code, answer = inbox.OutboundCodePeerFlood, cause
	case errors.Is(cause, userclient.ErrNotConnected):
		code, answer = inbox.OutboundCodeNotConnected, cause
	}
	slog.WarnContext(ctx, "an advice message was not sent", "outbound", id, "code", code)
	if err := command.outbound.MarkFailed(ctx, id, code); err != nil {
		slog.ErrorContext(ctx, "could not record a failed advice message", "outbound", id, "error", err)
	}
	return answer
}

// replay answers a request again with the outcome of the earlier send that used its idempotency key.
func replay(earlier *inbox.OutboundRecord, err error) (int64, error) {
	switch {
	case err != nil:
		return 0, err
	case earlier == nil:
		return 0, inbox.ErrSendFailed
	case earlier.Status == inbox.OutboundSent && earlier.TelegramMessageID != nil:
		return *earlier.TelegramMessageID, nil
	case earlier.Status == inbox.OutboundPending:
		return 0, inbox.ErrSendInProgress
	}
	return 0, failureOf(earlier.Error)
}

// failureOf is the error a stored failure code stands for.
func failureOf(code *string) error {
	if code == nil {
		return inbox.ErrSendFailed
	}
	if seconds, found := strings.CutPrefix(*code, inbox.OutboundCodeFloodWait); found {
		if count, err := strconv.Atoi(seconds); err == nil {
			return &userclient.FloodWaitError{Seconds: count}
		}
	}
	switch *code {
	case inbox.OutboundCodePeerFlood:
		return &userclient.PeerFloodError{}
	case inbox.OutboundCodeNotConnected:
		return userclient.ErrNotConnected
	}
	return inbox.ErrSendFailed
}
