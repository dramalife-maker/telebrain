package inbox

import (
	"context"
	"errors"
	"time"
)

// Errors of the advice actions.
var (
	// ErrAdviceNotFound is an action on an advice that does not exist.
	ErrAdviceNotFound = errors.New("advice not found")
	// ErrAdviceInvalidState is an action on an advice that is not delivered, or already dismissed or resolved.
	ErrAdviceInvalidState = errors.New("advice is not open")
	// ErrAdviceHasTodo refuses to make tracked an advice a todo is linked to; its text is what the owner reads.
	ErrAdviceHasTodo = errors.New("這則已轉待辦，請在待辦裡處理")
	// ErrAdviceKind is a kind that is not action, fyi or track.
	ErrAdviceKind = errors.New("unknown advice kind")
	// ErrAdviceTracking is a tracking the owner edited that does not pass AdviceTracking.Clean.
	ErrAdviceTracking = errors.New("invalid advice tracking")
)

// NewAdviceBatch is the advice batch a run creates; its Sources own the messages the batch covers.
type NewAdviceBatch struct {
	SourceChatID    int64
	SourceThreadKey string
	ChatTitle       *string
	ThreadTitle     *string
	InputSnapshot   string
	HomeChatID      int64
	HomeThreadID    *int64
	// Sources are the inbound messages the batch owns; a message is owned by one batch.
	Sources []SourceRef
	// SnapshotMaxMessageID is the largest message id written into the snapshot, anchors and context alike.
	SnapshotMaxMessageID int64
}

// AdviceExpiry names what makes an undelivered batch obsolete.
type AdviceExpiry struct {
	// CreatedBefore expires batches created earlier than this instant.
	CreatedBefore time.Time
	HomeChatID    int64
	HomeThreadID  *int64
	// WhitelistedChats are the chats a batch may still come from.
	WhitelistedChats []int64
}

// GroupMemberUpdate is the new result of one member of a topic group.
type GroupMemberUpdate struct {
	AdviceID int64
	ContentChange
}

// ContentChange is the new content a re-evaluation writes over an open advice. The stored memo, awaiting_owner_since and
// own_chat_draft always stay, and so does the stored title when ResultJSON has none. Without KindAndTracking the stored
// kind, tracking and next reminder stay too; with it the kind and tracking of ResultJSON are written, and, unless
// KeepRemind is set, TrackNextRemindAt with them, nil clearing it.
type ContentChange struct {
	ResultJSON        string
	KindAndTracking   bool
	TrackNextRemindAt *time.Time
	// KeepRemind leaves the stored next reminder as it is.
	KeepRemind bool
	// StartsTracking marks a change that makes the advice tracked; an advice with a linked todo refuses it.
	StartsTracking bool
}

// TrackingStart is the tracking an advice starts with and its first reminder.
type TrackingStart struct {
	Tracking AdviceTracking
	RemindAt time.Time
}

// GroupCommit is the outcome of a topic group re-evaluation, written in one transaction.
type GroupCommit struct {
	MemberIDs []int64
	// States is the state of each member as the evaluation began; a member without one counts as an action.
	States map[int64]AdviceState
	// Watermark is the largest triggering message id; every member moves to it.
	Watermark   int64
	Assignments []GroupAssignment
	Updates     []GroupMemberUpdate
	// Resolutions are the members that end, at ResolvedAt.
	Resolutions []int64
	ResolvedAt  time.Time
	// NewBatch holds the inbound messages assigned to no member.
	NewBatch *NewAdviceBatch
}

// AdviceDiscussionMessage is a message of the discussion of an advice.
type AdviceDiscussionMessage struct {
	AdviceID          int64
	Role              string
	Text              string
	Via               string
	ChatID            int64
	ThreadID          *int64
	TelegramMessageID *int64
}

// AdviceDiscussionEntry is a stored message of the discussion of an advice.
type AdviceDiscussionEntry struct {
	ID                int64
	AdviceID          int64
	Role              string
	Text              string
	Via               string
	ChatID            int64
	ThreadID          *int64
	TelegramMessageID *int64
	CreatedAt         time.Time
}

// TodoAdvice finds the advice a todo is linked to.
type TodoAdvice interface {
	// AdviceIDsOfTodo lists the ids ascending; none for a todo without advice.
	AdviceIDsOfTodo(ctx context.Context, todoID int64) ([]int64, error)
}

// AdviceRepository stores the advice batches. Every state change is one conditional statement: a write whose
// precondition no longer holds changes nothing and reports false.
type AdviceRepository interface {
	// CreateBatch inserts a pending_analysis batch and the ownership of its sources; created is false and nothing
	// is written when a source already belongs to a batch.
	CreateBatch(ctx context.Context, batch NewAdviceBatch, now time.Time) (id int64, created bool, err error)
	// AssignedMessageIDs returns the messages of a topic that belong to a batch.
	AssignedMessageIDs(ctx context.Context, chatID int64, threadKey string) (map[int64]struct{}, error)
	// Get returns a batch; ErrAdviceNotFound when there is none.
	Get(ctx context.Context, id int64) (AdviceBatch, error)

	// RecordSkip ends an analysis that found nothing to advise.
	RecordSkip(ctx context.Context, id int64, now time.Time) (bool, error)
	// RecordSuccess stores the result of an analysis and makes the batch ready.
	RecordSuccess(ctx context.Context, id int64, resultJSON string, now time.Time) (bool, error)
	// RecordAnalysisFailure returns the batch to pending_analysis, or fails it once its attempts are spent.
	RecordAnalysisFailure(ctx context.Context, id int64, message string, maxAttempts int, now time.Time) (bool, error)
	// ReserveAnalysis takes one analysis attempt; an exhausted batch becomes failed.
	ReserveAnalysis(ctx context.Context, id int64, now time.Time, maxAttempts int, retryDelay time.Duration) (bool, error)
	// ReserveDelivery takes one delivery attempt; an exhausted batch becomes failed.
	ReserveDelivery(ctx context.Context, id int64, now time.Time, maxAttempts int, retryDelay time.Duration) (bool, error)
	// RecordDeliverySuccess marks a batch sent; a batch that expired while the message was going out is sent too. The same
	// write sets remindAt, when given, as the next reminder of a tracked batch without a linked todo.
	RecordDeliverySuccess(ctx context.Context, id int64, sentMessageID int64, remindAt *time.Time, now time.Time) (bool, error)
	// RecordDeliveryFailure returns the batch to ready, or fails it once its attempts are spent.
	RecordDeliveryFailure(ctx context.Context, id int64, message string, maxAttempts int, now time.Time) (bool, error)
	// RecordDeliveryBusy gives back the delivery attempt of a batch whose home was busy.
	RecordDeliveryBusy(ctx context.Context, id int64, now time.Time) error
	// ReleaseReservations makes the batches whose attempt a previous process reserved due again; the attempts stay
	// counted. It returns how many it released.
	ReleaseReservations(ctx context.Context, now time.Time) (int64, error)
	// Expire ends an undelivered batch.
	Expire(ctx context.Context, id int64, reason string, now time.Time) (bool, error)
	// ExpireStale ends every undelivered batch the rule makes obsolete and returns how many.
	ExpireStale(ctx context.Context, rule AdviceExpiry, now time.Time) (int64, error)
	// Prune deletes the finished batches last updated at or before cutoff; an open tracked advice is kept.
	Prune(ctx context.Context, cutoff time.Time) (int64, error)

	LoadDueAnalysis(ctx context.Context, now time.Time, limit int) ([]AdviceBatch, error)
	LoadDueDelivery(ctx context.Context, now time.Time, limit int) ([]AdviceBatch, error)
	// ListTopicGroup returns the open batches of a topic delivered in the 24 hours before now or tracked, newest first, at
	// most 5.
	ListTopicGroup(ctx context.Context, chatID int64, threadKey string, now time.Time) ([]AdviceBatch, error)
	// ListOpenSuggestions returns at most 10 batches an analysis may refer to; onlyChat, when not nil, is the one source
	// chat they come from.
	ListOpenSuggestions(ctx context.Context, now time.Time, onlyChat *int64) ([]OpenSuggestion, error)
	// ListRecentlyDismissed returns at most 10 batches the owner dismissed in the 24 hours up to now, latest first, of
	// onlyChat when it is not nil.
	ListRecentlyDismissed(ctx context.Context, now time.Time, onlyChat *int64) ([]OpenSuggestion, error)
	// TopicHasUnsent reports whether a topic has a batch that is pending_analysis or ready.
	TopicHasUnsent(ctx context.Context, chatID int64, threadKey string) (bool, error)
	// ListOpenSent returns the open batches that have a watermark, oldest first.
	ListOpenSent(ctx context.Context) ([]AdviceBatch, error)
	// ListActive returns the open batches, newest first.
	ListActive(ctx context.Context) ([]AdviceBatch, error)
	// ListDelivered returns every delivered batch that is still kept, dismissed and resolved ones included, newest first.
	ListDelivered(ctx context.Context) ([]AdviceBatch, error)
	// ResolveReply returns the advice a Telegram message of a chat belongs to: the one whose home notice it is, else the
	// one whose discussion holds it. The topic plays no part.
	ResolveReply(ctx context.Context, chatID, messageID int64) (adviceID int64, found bool, err error)

	ReserveReeval(ctx context.Context, id int64, now time.Time, retryDelay time.Duration) (bool, error)
	AdvanceExhaustedReeval(ctx context.Context, id int64, watermark int64, now time.Time) error
	// RecordReevalFailure notes a failed re-evaluation; exhausted is true when the attempts were spent and the watermark moved.
	RecordReevalFailure(ctx context.Context, id int64, message string, watermark int64, now time.Time) (exhausted bool, err error)
	// The commits of a re-evaluation write only while the batch is open and in the state the evaluation began with,
	// and report false otherwise, writing nothing. A resolved decision, here or in a group commit, leaves an
	// automatically answered advice open and marks it AwaitingOwner.
	CommitReevalResolved(ctx context.Context, id int64, state AdviceState, resolvedAt time.Time, watermark int64, inbound []SourceRef) (bool, error)
	CommitReevalUpdate(ctx context.Context, id int64, state AdviceState, resultJSON string, watermark int64, inbound []SourceRef, now time.Time) (bool, error)
	// CommitReevalChange is CommitReevalUpdate with the whole content change.
	CommitReevalChange(ctx context.Context, id int64, state AdviceState, change ContentChange, watermark int64, inbound []SourceRef, now time.Time) (bool, error)
	CommitReevalSeparate(ctx context.Context, id int64, state AdviceState, watermark int64, now time.Time) (bool, error)
	// CommitReevalUnchanged moves the watermark of the batch and claims the inbound messages, leaving the content.
	CommitReevalUnchanged(ctx context.Context, id int64, state AdviceState, watermark int64, inbound []SourceRef, now time.Time) (bool, error)
	// ReleaseStaleReeval gives back the reserved attempt of an open batch that left the state and makes it due again.
	ReleaseStaleReeval(ctx context.Context, id int64, state AdviceState, now time.Time) error
	// CommitCounterpart writes the check of a tracked batch that is still in commit.State; false otherwise.
	CommitCounterpart(ctx context.Context, id int64, commit CounterpartCommit, now time.Time) (bool, error)
	ReserveGroupReeval(ctx context.Context, memberIDs []int64, now time.Time, retryDelay time.Duration) (bool, error)
	RecordGroupReevalFailure(ctx context.Context, memberIDs []int64, message string, watermark int64, now time.Time) (exhausted bool, err error)
	AdvanceExhaustedGroupReeval(ctx context.Context, memberIDs []int64, watermark int64, now time.Time) error
	// CommitGroupReeval writes a group outcome atomically; committed is false when a member is no longer open or a new
	// batch's source is owned. A member that left its state is dropped: nothing of the outcome is written for it, its
	// watermark stays and its reserved attempt is given back.
	CommitGroupReeval(ctx context.Context, commit GroupCommit, now time.Time) (dropped []int64, committed bool, err error)

	// SetSourceTitles fills the source titles that are still blank.
	SetSourceTitles(ctx context.Context, id int64, chat, topic *string, now time.Time) error
	// SetTodoRef records the todo of an open advice that has none; false otherwise. A non-blank autoContent is recorded
	// as what was last written into that todo from the advice, when the todo holds exactly it. A todo that is already done or
	// cancelled resolves the advice in the same write.
	SetTodoRef(ctx context.Context, id int64, todoRef, autoContent string, now time.Time) (bool, error)
	// SurfacedSources returns the sources owned by a ready or sent batch, dismissed and resolved ones included.
	SurfacedSources(ctx context.Context) (map[SourceRef]struct{}, error)
	// ListAwaitingOwner returns which of the advice are AwaitingOwner with nothing done by the owner since: no discussion
	// message, manual send, change of kind, adopted or kept proposal, or saved memory.
	ListAwaitingOwner(ctx context.Context, ids []int64) (map[int64]bool, error)
	// LatestOwnedInbound returns the owned inbound message with the largest id; false when the batch owns none.
	LatestOwnedInbound(ctx context.Context, id int64) (SourceRef, bool, error)
	// Dismiss and Restore return ErrAdviceNotFound or ErrAdviceInvalidState. A nil reason dismisses with reason unknown.
	Dismiss(ctx context.Context, id int64, reason *DismissReason, now time.Time) error
	Restore(ctx context.Context, id int64, now time.Time) error
	// SetKind changes the kind of an open advice and nothing else of it; ErrAdviceNotFound or ErrAdviceInvalidState.
	SetKind(ctx context.Context, id int64, kind AdviceKind, now time.Time) error
	// StartTracking makes an open advice of another kind tracked with the tracking and the next reminder, as an owner's
	// change of kind; ErrAdviceNotFound or ErrAdviceInvalidState.
	StartTracking(ctx context.Context, id int64, tracking AdviceTracking, remindAt time.Time, now time.Time) error
	// SaveTracking writes whom and what an open tracked advice waits for and its due date, an empty one removed, and
	// its next reminder when remindAt is set; the rest of the tracking stays. false when it is not such an advice.
	SaveTracking(ctx context.Context, id int64, tracking AdviceTracking, remindAt *time.Time, now time.Time) (bool, error)
	// SetTrackRemind sets the next reminder of an open tracked advice; false when it is not one.
	SetTrackRemind(ctx context.Context, id int64, remindAt time.Time, now time.Time) (bool, error)
	// PostponeTrackRemind moves the next reminder of an open tracked advice to until, never to an earlier time than the
	// one it has.
	PostponeTrackRemind(ctx context.Context, id int64, until time.Time, now time.Time) error
	// DueTrackReminders returns the open tracked advice whose next reminder is at or before now, earliest first, at most
	// limit.
	DueTrackReminders(ctx context.Context, now time.Time, limit int) ([]AdviceBatch, error)
	// OwnedInbound returns the inbound messages a batch owns, by message id ascending.
	OwnedInbound(ctx context.Context, id int64) ([]SourceRef, error)
	// RecordDiscussionMessage appends a message to the discussion of an advice; a message with a Telegram message id that
	// the chat already has is not recorded again and recorded is false.
	RecordDiscussionMessage(ctx context.Context, message AdviceDiscussionMessage, now time.Time) (recorded bool, err error)
	// ListDiscussion returns the discussion of an advice, oldest first.
	ListDiscussion(ctx context.Context, adviceID int64) ([]AdviceDiscussionEntry, error)
	// LastTelegramMessageID returns the Telegram message id of the newest discussion message that has one.
	LastTelegramMessageID(ctx context.Context, adviceID int64) (messageID int64, found bool, err error)
	// SetProposal replaces the proposal and the answers of an advice that was delivered; false otherwise.
	SetProposal(ctx context.Context, id int64, proposalJSON, answersJSON *string, now time.Time) (bool, error)
	// AdoptDraft stores the result with the adopted fields and clears the proposal of a delivered advice that has one,
	// and its answers when clearAnswers is set; a resulting kind other than track has no next reminder. With start an
	// open advice of another kind becomes tracked in the same transaction, and one with a linked todo is
	// ErrAdviceHasTodo with nothing written.
	AdoptDraft(ctx context.Context, id int64, resultJSON string, clearAnswers bool, start *TrackingStart, now time.Time) (bool, error)
	// ClearProposal drops the proposal of an advice that has one; false otherwise.
	ClearProposal(ctx context.Context, id int64, now time.Time) (bool, error)
}
