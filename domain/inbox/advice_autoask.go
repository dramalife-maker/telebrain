package inbox

import (
	"context"
	"strings"
	"time"
)

// Limits of automatic asking. The numbers are fixed in the program.
const (
	// AutoAskMaxPerAdvice is how many automatic questions one advice may get.
	AutoAskMaxPerAdvice = 3
	// AutoAskMaxPerDay is how many automatic questions may be sent in a Taiwan day.
	AutoAskMaxPerDay = 50
	// AutoAskMaxPerChatHour is how many automatic questions one chat may get in the last 60 minutes.
	AutoAskMaxPerChatHour = 6
	// AutoAskMinGap is the least time between two automatic questions.
	AutoAskMinGap = 60 * time.Second
	// AutoAskWait is how long the content of an advice must stand without the owner acting before it is asked about.
	AutoAskWait = 10 * time.Minute
	// AutoAskPrefix opens every automatic send, so the other side and the capture can tell it from the owner.
	AutoAskPrefix = "（助理代回）"
	// autoAskFormerPrefix opened the automatic questions sent before drafts were sent.
	autoAskFormerPrefix = "（助理代問）"
)

// FromAnAssistant reports whether a message opens with the prefix of an automatic send, this one or the former.
func FromAnAssistant(text string) bool {
	return strings.HasPrefix(text, AutoAskPrefix) || strings.HasPrefix(text, autoAskFormerPrefix)
}

// AutoAskFacts is what the repository knows about an advice that decides whether it may be asked about.
type AutoAskFacts struct {
	Batch AdviceBatch
	// ContentAt is when the current content was made: the later of the delivery and the last input the advice took in.
	ContentAt time.Time
	// OwnerActedAt is the latest thing the owner did to the advice that is not a row of its own elsewhere: a discussion
	// message, a manual send, a change of kind, adopting or keeping a proposal; nil when none.
	OwnerActedAt *time.Time
	// HasMemory is whether a memory was saved from the advice.
	HasMemory bool
	// AutoSent is how many automatic questions were sent for the advice.
	AutoSent int
	// InputIDs are the message ids of the inbound messages the advice owns.
	InputIDs []int64
}

// AutoAskRepository is what automatic asking reads and writes besides the advice and outbound repositories.
type AutoAskRepository interface {
	// ListAutoAskFacts returns the facts of the open delivered advice, lowest id first.
	ListAutoAskFacts(ctx context.Context) ([]AutoAskFacts, error)
	// MarkAutoAskAttempt records the content fingerprint an automatic question is attempted for.
	MarkAutoAskAttempt(ctx context.Context, id int64, fingerprint string) error
}

// AutoSendCounts reads the automatic sends the limits are counted from.
type AutoSendCounts interface {
	// AutoSentBetween counts the automatic sends created in [from, to).
	AutoSentBetween(ctx context.Context, from, to time.Time) (int, error)
	// AutoSentInChatSince counts the automatic sends to a chat created after since.
	AutoSentInChatSince(ctx context.Context, chatID int64, since time.Time) (int, error)
	// AutoSentByAdvice counts the automatic sends of each of the advice; an advice without one is not in the map.
	AutoSentByAdvice(ctx context.Context, adviceIDs []int64) (map[int64]int, error)
	// ListAutoSent returns the automatic sends created in [from, to), oldest first.
	ListAutoSent(ctx context.Context, from, to time.Time) ([]OutboundRecord, error)
	// LastAutoSentAt is the creation time of the latest automatic send; false when there is none.
	LastAutoSentAt(ctx context.Context) (time.Time, bool, error)
}
