package inbox

import (
	"fmt"
	"time"

	"telebrain/domain/entityref"
)

// AdviceStatus is the state of an advice batch.
type AdviceStatus string

// Advice states: pending_analysis → ignored | ready → sent; pending_analysis and ready end as failed or expired.
const (
	AdvicePendingAnalysis AdviceStatus = "pending_analysis"
	AdviceIgnored         AdviceStatus = "ignored"
	AdviceReady           AdviceStatus = "ready"
	AdviceSent            AdviceStatus = "sent"
	AdviceFailed          AdviceStatus = "failed"
	AdviceExpired         AdviceStatus = "expired"
)

// SourceRef identifies a captured message: the chat, the forum topic ("" outside topics) and the message id.
type SourceRef struct {
	ChatID    int64
	ThreadKey string
	MessageID int64
}

// AdviceBatch is one row of inbox_advice_batches.
type AdviceBatch struct {
	ID                  int64
	SourceChatID        int64
	SourceThreadKey     string
	SourceChatTitle     *string
	SourceThreadTitle   *string
	InputSnapshot       string
	ResultJSON          *string
	Status              AdviceStatus
	AnalysisAttempts    int
	DeliveryAttempts    int
	NextAttemptAt       time.Time
	LastError           *string
	HomeChatID          int64
	HomeThreadID        *int64
	SentMessageID       *int64
	SentAt              *time.Time
	DismissedAt         *time.Time
	ResolvedAt          *time.Time
	ReevalWatermark     *int64
	ReevalAttempts      int
	ReevalNextAttemptAt *time.Time
	ProposalJSON        *string
	AnswersJSON         *string
	// TodoRef is the latest linked todo, for display. TodoIDs are the todos the advice is linked to, ascending; whether
	// the advice has a todo is decided by them, never by TodoRef.
	TodoRef *string
	TodoIDs []int64
	// AutoAskFingerprint is the content fingerprint an automatic question was last attempted for; OwnerActedAt is when the
	// owner last changed the kind of the advice or adopted or kept a proposal.
	AutoAskFingerprint *string
	OwnerActedAt       *time.Time
	// TrackNextRemindAt is the next reminder of the advice, read only while it is open and of kind track.
	TrackNextRemindAt *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
	// PhotoPaths are the files of the photos the advice holds. They are no column: only the advice a discussion turn is
	// given carries them.
	PhotoPaths []string
	// SentByOwner are the messages the owner most recently sent from their own account for the advice, oldest first. They
	// are no column either: only the advice a discussion turn is given carries them.
	SentByOwner []string
}

// HasTodo reports whether the advice is linked to a todo.
func (batch AdviceBatch) HasTodo() bool { return len(batch.TodoIDs) > 0 }

// TodoLabel is how the todos of an advice are named in a short line: "T-12" for one, "T-12 等 2 筆" for several.
func TodoLabel(ids []int64) string {
	switch len(ids) {
	case 0:
		return ""
	case 1:
		return entityref.Format(entityref.Todo, ids[0])
	default:
		return fmt.Sprintf("%s 等 %d 筆", entityref.Format(entityref.Todo, ids[0]), len(ids))
	}
}

// Open reports whether the advice was delivered and is neither dismissed nor resolved.
func (batch AdviceBatch) Open() bool {
	return batch.Status == AdviceSent && batch.DismissedAt == nil && batch.ResolvedAt == nil
}

// OpenSuggestion is an unresolved advice an initial analysis may refer to; Summary is not truncated yet.
type OpenSuggestion struct {
	ID                int64
	SourceChatTitle   *string
	SourceThreadTitle *string
	Summary           string
	// Reason is why the owner dismissed it, for an item of the recently dismissed list; nil when the reason is unknown
	// or the suggestion is open.
	Reason *DismissReason
}
