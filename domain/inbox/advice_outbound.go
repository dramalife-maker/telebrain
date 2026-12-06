package inbox

import (
	"context"
	"errors"
	"strconv"
	"time"

	"telebrain/domain/userclient"
)

// Origins and statuses of an outbound record; automatic asking owns OutboundAuto and OutboundRejected.
const (
	OutboundManual   = "manual"
	OutboundAuto     = "auto"
	OutboundDraft    = "draft"
	OutboundQuestion = "question"

	OutboundPending  = "pending"
	OutboundSent     = "sent"
	OutboundFailed   = "failed"
	OutboundRejected = "rejected"
)

// Errors of sending an advice message from the owner's account.
var (
	// ErrAdviceSendDisabled is a send while features.advice_send is off.
	ErrAdviceSendDisabled = errors.New("建議一鍵代發未開啟")
	// ErrSendText is a text that is blank, longer than MaxOutboundChars, or has no valid kind.
	ErrSendText = errors.New("內容不可為空，且不得超過 4096 字")
	// ErrSendPlaceholder is a text that still holds an unfilled [請填入…].
	ErrSendPlaceholder = errors.New("內容還有未填的 [請填入…]")
	// ErrSendKind is an origin kind that is neither draft nor question, or a question index the advice does not have.
	ErrSendKind = errors.New("無效的送出類型")
	// ErrSendKey is an idempotency key that is too long.
	ErrSendKey = errors.New("無效的送出識別")
	// ErrSendInProgress is a repeated request whose first send has not finished.
	ErrSendInProgress = errors.New("這則正在送出")
	// ErrSendFailed is a send Telegram or the connection refused for a reason that has no wait; the log holds the cause.
	ErrSendFailed = errors.New("送出失敗")
)

// Error codes stored on a failed send; they never hold message text.
const (
	OutboundCodePeerFlood    = "peer_flood"
	OutboundCodeNotConnected = "not_connected"
	OutboundCodeSendFailed   = "send_failed"
	OutboundCodeFloodWait    = "flood_wait_"
	// OutboundCodeStale marks a send that stayed pending past OutboundStaleAfter.
	OutboundCodeStale = "stale_pending"
)

// MaxOutboundChars is the longest text a send may carry (Telegram's limit for a message).
const MaxOutboundChars = 4096

// MaxIdempotencyKeyChars is the longest idempotency key a request may carry.
const MaxIdempotencyKeyChars = 64

// AdviceSendSwitch reads features.advice_send on every call, so a saved change takes effect at once.
type AdviceSendSwitch interface {
	Enabled(ctx context.Context) (bool, error)
}

// OutboundStaleAfter is how long a send may stay pending before a restart marks it failed.
const OutboundStaleAfter = 5 * time.Minute

// NewOutbound is a send about to be made. AdviceID names the advice it answers; Origin is manual or auto, Kind draft or
// question. IdempotencyKey is empty for a send that does not deduplicate.
type NewOutbound struct {
	AdviceID         int64
	Origin           string
	Kind             string
	Text             string
	ChatID           int64
	ThreadKey        string
	ReplyToMessageID *int64
	IdempotencyKey   string
}

// OutboundRecord is a stored send. AdviceID is nil once the advice was pruned; Error holds a code, never message text.
type OutboundRecord struct {
	ID                int64
	AdviceID          *int64
	Origin            string
	Kind              string
	Text              string
	ChatID            int64
	ThreadKey         string
	ReplyToMessageID  *int64
	TelegramMessageID *int64
	Status            string
	Error             *string
	IdempotencyKey    *string
	CreatedAt         time.Time
}

// OutboundRepository stores the messages sent from the owner's account for an advice.
type OutboundRepository interface {
	// Begin records a pending send. When the idempotency key was already used nothing is written and existing is the
	// record that used it.
	Begin(ctx context.Context, send NewOutbound, now time.Time) (id int64, existing *OutboundRecord, err error)
	// FindByKey returns the send that used the idempotency key; nil when none did.
	FindByKey(ctx context.Context, key string) (*OutboundRecord, error)
	// Reject records a send that was not made, with the reason code: status rejected and no Telegram message id.
	Reject(ctx context.Context, send NewOutbound, code string, now time.Time) error
	// MatchAuto reports whether an owner-account message of a chat is an automatic send: its Telegram id is that of one, or an
	// automatic send of the chat is still pending with the same text (the update can arrive before the send returns).
	MatchAuto(ctx context.Context, chatID, messageID int64, text string) (bool, error)
	// MarkSent completes a pending send with the id of its Telegram message.
	MarkSent(ctx context.Context, id, telegramMessageID int64) error
	// MarkFailed ends a pending send with an error code.
	MarkFailed(ctx context.Context, id int64, code string) error
	// ListForAdvice returns the sends of an advice, oldest first.
	ListForAdvice(ctx context.Context, adviceID int64) ([]OutboundRecord, error)
	// FailStalePending marks the sends still pending since before cutoff as failed and returns how many.
	FailStalePending(ctx context.Context, cutoff time.Time) (int64, error)
}

// OutboundFailure is the code a failed send is stored under and whether Telegram limits the account (a flood wait or a
// peer flood), which stops automatic asking.
func OutboundFailure(err error) (code string, limited bool) {
	var wait *userclient.FloodWaitError
	var flood *userclient.PeerFloodError
	switch {
	case errors.As(err, &wait):
		return OutboundCodeFloodWait + strconv.Itoa(wait.Seconds), true
	case errors.As(err, &flood):
		return OutboundCodePeerFlood, true
	case errors.Is(err, userclient.ErrNotConnected):
		return OutboundCodeNotConnected, false
	}
	return OutboundCodeSendFailed, false
}
