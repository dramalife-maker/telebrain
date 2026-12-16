package inbox

import (
	"context"
	"errors"
	"time"
)

// DecisionAction is what the owner did with an advice.
type DecisionAction string

// The recorded actions. The detail of each is JSON: kind {from,to}, send {draft,sent}, answer {question,answer},
// todo {ref}, memo {memory_id}; dismiss {reason} when the dismissal carried one, restore {reason} of the newest
// dismissal of the advice when it has one, otherwise NULL (reason unknown).
const (
	DecisionDismiss DecisionAction = "dismiss"
	DecisionRestore DecisionAction = "restore"
	DecisionKind    DecisionAction = "kind"
	DecisionTodo    DecisionAction = "todo"
	DecisionMemo    DecisionAction = "memo"
	DecisionSend    DecisionAction = "send"
	DecisionAnswer  DecisionAction = "answer"
)

// DismissReason is why the owner set an advice aside.
type DismissReason string

// The reasons of a dismissal.
const (
	// DismissHandled: the matter was already handled elsewhere.
	DismissHandled DismissReason = "handled"
	// DismissNotNeeded: the advice needed no handling.
	DismissNotNeeded DismissReason = "not_needed"
)

// Valid reports whether reason is one of the dismiss reasons.
func (reason DismissReason) Valid() bool {
	return reason == DismissHandled || reason == DismissNotNeeded
}

// Label is the button text of the reason.
func (reason DismissReason) Label() string {
	if reason == DismissHandled {
		return "已處理"
	}
	return "不需要"
}

// Limits of the texts a decision record keeps, in characters.
const (
	MaxDecisionSendChars   = 500
	MaxDecisionAnswerChars = 300
)

// Limits of habit proposals.
const (
	MaxHabitsPerRun      = 5
	MaxHabitTextChars    = 60
	MaxHabitReasonChars  = 120
	MaxHabitDecisions    = 50
	HabitRejectionMemory = 30 * 24 * time.Hour
	// MaxPromptHabits and MaxPromptHabitChars bound the habits one prompt carries.
	MaxPromptHabits     = 20
	MaxPromptHabitChars = 2000
)

// OwnerDecision is one recorded action with what its advice says now; AdviceTitle and Kind are empty when the advice is
// gone.
type OwnerDecision struct {
	AdviceID        *int64
	SourceChatID    int64
	SourceChatTitle *string
	Action          DecisionAction
	Detail          *string
	CreatedAt       time.Time
	AdviceTitle     string
	Kind            AdviceKind
}

// HabitStatus is where a proposed habit stands.
type HabitStatus string

// The statuses of a proposed habit.
const (
	HabitPending  HabitStatus = "pending"
	HabitAdopted  HabitStatus = "adopted"
	HabitRejected HabitStatus = "rejected"
	HabitExpired  HabitStatus = "expired"
)

// HabitSuggestion is one proposed habit. ChatID is the source chat it is limited to, nil for every chat;
// ReplacesMemoryID is the adopted habit it rewrites, nil for a new one. MessageChatID and MessageID are the message
// that carries its buttons, nil until that message was sent.
type HabitSuggestion struct {
	ID               int64
	RunDate          string
	Slot             int
	Text             string
	Reason           string
	ChatID           *int64
	ChatTitle        *string
	ReplacesMemoryID *int64
	Status           HabitStatus
	MessageChatID    *int64
	MessageID        *int64
}

// UnsentHabit is a pending proposal that has no message yet and when it was proposed.
type UnsentHabit struct {
	Suggestion HabitSuggestion
	ProposedAt time.Time
}

// Habit is an adopted habit: the memory that holds it. ChatID is the source chat it applies to, nil for every chat.
type Habit struct {
	MemoryID int64
	Text     string
	ChatID   *int64
}

// Failures of a habit decision.
var (
	ErrHabitNotFound = errors.New("habit proposal not found")
	ErrHabitHandled  = errors.New("habit proposal was already handled")
)

// HabitRepository stores the decision records, the proposed habits and reads the adopted ones.
type HabitRepository interface {
	// RunDate is the Taiwan date of the last daily run, blank before the first one.
	RunDate(ctx context.Context) (string, error)
	SetRunDate(ctx context.Context, date string) error
	// ExpirePending ends every pending proposal and returns them.
	ExpirePending(ctx context.Context) ([]HabitSuggestion, error)
	// DecisionsSince returns the newest limit analysable records made at or after since, oldest first: a dismiss or
	// restore record counts only with the reason not_needed, the others are left out before the limit.
	DecisionsSince(ctx context.Context, since time.Time, limit int) ([]OwnerDecision, error)
	// Adopted returns the habits that have not expired on today, ordered by memory id.
	Adopted(ctx context.Context, today string) ([]Habit, error)
	// RejectedSince returns the texts of the proposals rejected at or after since.
	RejectedSince(ctx context.Context, since time.Time) ([]string, error)
	// Propose stores the proposals of one run as pending and returns them with their ids.
	Propose(ctx context.Context, proposals []HabitSuggestion, now time.Time) ([]HabitSuggestion, error)
	// SetMessage records the message that carries the buttons of the proposals.
	SetMessage(ctx context.Context, ids []int64, chatID, messageID int64) error
	// Unsent returns the pending proposals that have no message yet and when each was proposed, ordered by slot.
	Unsent(ctx context.Context) ([]UnsentHabit, error)
	// Suggestion returns the proposal, or ErrHabitNotFound.
	Suggestion(ctx context.Context, id int64) (HabitSuggestion, error)
	// OfMessage returns the proposals of a message, ordered by slot.
	OfMessage(ctx context.Context, chatID, messageID int64) ([]HabitSuggestion, error)
	// Adopt turns a pending proposal into a habit memory in one transaction: it rewrites the habit it replaces, or adds
	// a memory. ErrHabitHandled for a proposal that is not pending, memory.ErrAtLimit when no memory can be added; both
	// change nothing.
	Adopt(ctx context.Context, id int64, now time.Time) error
	// Reject ends a pending proposal as rejected; ErrHabitHandled for one that is not pending.
	Reject(ctx context.Context, id int64, now time.Time) error
}
