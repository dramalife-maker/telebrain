package inbox

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"telebrain/domain/chat"
	domain "telebrain/domain/inbox"
)

// Discussion is the discussion of advice as the brain takes part in it: a reply to the notice of an advice, or to a message
// of its discussion, belongs to that advice.
type Discussion struct {
	Repo domain.AdviceRepository
	// Sessions keeps the brain session of each advice; nil keeps none, so every turn opens a new session.
	Sessions domain.AdviceSessionStore
	// Delivery lets a reply wait for the notice it replies to to be recorded as delivered; nil waits for nothing.
	Delivery interface{ AwaitDelivery() }
	// Photos are the photos of the advice; nil gives a discussion none.
	Photos domain.PhotoReader
	// Outbound holds the messages sent from the owner's account; nil tells a discussion of none.
	Outbound domain.OutboundRepository
	// Now is the clock; time.Now in production.
	Now func() time.Time
}

// Resolve implements brain.AdviceDiscussion. The message is recorded in the discussion at most once, however often
// Telegram delivers it; an advice that is resolved takes no more discussion.
func (discussion *Discussion) Resolve(ctx context.Context, message chat.IncomingMessage) (domain.AdviceBatch, bool) {
	if message.ReplyToMessageID == nil {
		return domain.AdviceBatch{}, false
	}
	replyTo, replyErr := strconv.ParseInt(*message.ReplyToMessageID, 10, 64)
	chatID, chatErr := strconv.ParseInt(message.ConversationID, 10, 64)
	if replyErr != nil || chatErr != nil {
		return domain.AdviceBatch{}, false
	}
	if discussion.Delivery != nil {
		discussion.Delivery.AwaitDelivery()
	}
	id, found, err := discussion.Repo.ResolveReply(ctx, chatID, replyTo)
	if err != nil || !found {
		logFailure(ctx, "could not resolve the advice a reply belongs to", err)
		return domain.AdviceBatch{}, false
	}
	batch, err := discussion.Repo.Get(ctx, id)
	if err != nil {
		if !errors.Is(err, domain.ErrAdviceNotFound) {
			logFailure(ctx, "could not read the advice a reply belongs to", err)
		}
		return domain.AdviceBatch{}, false
	}
	if batch.ResolvedAt != nil {
		return domain.AdviceBatch{}, false
	}
	var messageID *int64
	if number, parseErr := strconv.ParseInt(message.MessageID, 10, 64); parseErr == nil {
		messageID = &number
	}
	_, err = discussion.Repo.RecordDiscussionMessage(ctx, domain.AdviceDiscussionMessage{
		AdviceID: id, Role: "user", Text: message.Text, Via: "telegram", ChatID: chatID, ThreadID: threadNumber(message.ThreadID), TelegramMessageID: messageID,
	}, discussion.Now())
	logFailure(ctx, "could not record the discussion message of the user", err)
	return discussion.withSent(ctx, discussion.withPhotos(ctx, batch)), true
}

// recentSentMessages is how many of the owner's latest sends a discussion turn is told about.
const recentSentMessages = 5

// withSent gives the advice the messages the owner most recently sent for it, so the brain knows what was already asked.
func (discussion *Discussion) withSent(ctx context.Context, batch domain.AdviceBatch) domain.AdviceBatch {
	if discussion.Outbound == nil {
		return batch
	}
	records, err := discussion.Outbound.ListForAdvice(ctx, batch.ID)
	logFailure(ctx, "could not list the messages sent for the advice", err)
	var sent []string
	for _, record := range records {
		if record.Status == domain.OutboundSent {
			sent = append(sent, record.Text)
		}
	}
	batch.SentByOwner = sent[max(len(sent)-recentSentMessages, 0):]
	return batch
}

// withPhotos gives the advice the files of its photos.
func (discussion *Discussion) withPhotos(ctx context.Context, batch domain.AdviceBatch) domain.AdviceBatch {
	if discussion.Photos == nil {
		return batch
	}
	photos, err := discussion.Photos.List(batch.ID)
	logFailure(ctx, "could not list the photos of the advice", err)
	for _, photo := range photos {
		batch.PhotoPaths = append(batch.PhotoPaths, photo.Path)
	}
	return batch
}

// RecordReply implements brain.AdviceDiscussion.
func (discussion *Discussion) RecordReply(ctx context.Context, adviceID int64, text, chatID string, threadID *string, messageID *int64) {
	chatNumber, err := strconv.ParseInt(chatID, 10, 64)
	if err != nil {
		return
	}
	_, err = discussion.Repo.RecordDiscussionMessage(ctx, domain.AdviceDiscussionMessage{
		AdviceID: adviceID, Role: "brain", Text: text, Via: "telegram", ChatID: chatNumber, ThreadID: threadNumber(threadID), TelegramMessageID: messageID,
	}, discussion.Now())
	logFailure(ctx, "could not record the discussion reply of the brain", err)
}

// Find implements brain.AdviceDiscussion.
func (discussion *Discussion) Find(ctx context.Context, adviceID int64) (domain.AdviceBatch, bool, error) {
	batch, err := discussion.Repo.Get(ctx, adviceID)
	if errors.Is(err, domain.ErrAdviceNotFound) {
		return domain.AdviceBatch{}, false, nil
	}
	if err != nil {
		return domain.AdviceBatch{}, false, err
	}
	return batch, true, nil
}

// RecordFollowup implements brain.AdviceDiscussion. The result is listed as a message of the brain written on the
// console, which is what the discussion table accepts.
func (discussion *Discussion) RecordFollowup(ctx context.Context, advice domain.AdviceBatch, text string) {
	_, err := discussion.Repo.RecordDiscussionMessage(ctx, domain.AdviceDiscussionMessage{
		AdviceID: advice.ID, Role: "brain", Text: text, Via: "console", ChatID: advice.HomeChatID, ThreadID: advice.HomeThreadID,
	}, discussion.Now())
	logFailure(ctx, "could not record a followup result in the discussion", err)
}

// LoadSession implements brain.AdviceDiscussion.
func (discussion *Discussion) LoadSession(ctx context.Context, adviceID int64) (domain.AdviceSession, bool, error) {
	if discussion.Sessions == nil {
		return domain.AdviceSession{}, false, nil
	}
	return discussion.Sessions.LoadSession(ctx, adviceID)
}

// SaveSession implements brain.AdviceDiscussion.
func (discussion *Discussion) SaveSession(ctx context.Context, adviceID int64, session domain.AdviceSession) error {
	if discussion.Sessions == nil {
		return nil
	}
	return discussion.Sessions.SaveSession(ctx, adviceID, session)
}

func threadNumber(thread *string) *int64 {
	if thread == nil {
		return nil
	}
	number, err := strconv.ParseInt(*thread, 10, 64)
	if err != nil {
		return nil
	}
	return &number
}

func logFailure(ctx context.Context, message string, err error) {
	if err != nil {
		slog.WarnContext(ctx, message, "error", err)
	}
}
