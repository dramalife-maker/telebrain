package command

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"telebrain/domain/inbox"
)

// AdviceOutcome is how an accept of an advice ended.
type AdviceOutcome int

// Outcomes of AcceptAdvice.
const (
	// AdviceAdded is a source added to the todos now; Ref is the todo id as digits.
	AdviceAdded AdviceOutcome = iota
	// AdviceAlreadyAdded is an advice whose source is already a todo; Ref is the id of its latest todo as digits.
	AdviceAlreadyAdded
	// AdviceProcessing is an add of the source that is still in progress.
	AdviceProcessing
	// AdviceInvalidState is an advice that is not open, or whose source was set aside.
	AdviceInvalidState
	// AdviceNoSource is an advice that owns no inbound message.
	AdviceNoSource
	// AdviceNotFound is an advice that does not exist.
	AdviceNotFound
	// AdviceSourceMissing is a source message that is no longer in the chat file.
	AdviceSourceMissing
	// AdviceFailed is a destination that refused or failed; Reason says why and the advice has no todo.
	AdviceFailed
)

// AdviceAccepted is the result of AcceptAdvice.
type AdviceAccepted struct {
	Outcome AdviceOutcome
	Ref     string
	Reason  string
}

// AcceptAdvice adds the newest inbound message an advice owns to the todos and records the todo on the advice.
type AcceptAdvice struct {
	advice     inbox.AdviceRepository
	candidates inbox.CandidateRepository
	records    inbox.RecordFinder
	add        *AddCandidate
	now        func() time.Time
}

// NewAcceptAdvice creates the command; now is time.Now in production.
func NewAcceptAdvice(advice inbox.AdviceRepository, candidates inbox.CandidateRepository, records inbox.RecordFinder, add *AddCandidate, now func() time.Time) *AcceptAdvice {
	return &AcceptAdvice{advice: advice, candidates: candidates, records: records, add: add, now: now}
}

// Handle adds the source of the advice. A source without a candidate gets one from its raw message first. The error is a
// database failure; every other end is an outcome.
func (command *AcceptAdvice) Handle(ctx context.Context, id int64) (AdviceAccepted, error) {
	advice, err := command.advice.Get(ctx, id)
	switch {
	case errors.Is(err, inbox.ErrAdviceNotFound):
		return AdviceAccepted{Outcome: AdviceNotFound}, nil
	case err != nil:
		return AdviceAccepted{}, err
	case !advice.Open():
		return AdviceAccepted{Outcome: AdviceInvalidState}, nil
	case advice.HasTodo():
		return AdviceAccepted{Outcome: AdviceAlreadyAdded, Ref: strconv.FormatInt(advice.TodoIDs[len(advice.TodoIDs)-1], 10)}, nil
	}
	source, owned, err := command.advice.LatestOwnedInbound(ctx, id)
	if err != nil {
		return AdviceAccepted{}, err
	}
	if !owned {
		return AdviceAccepted{Outcome: AdviceNoSource}, nil
	}
	candidate, found, err := command.candidateOf(ctx, source)
	if err != nil {
		return AdviceAccepted{}, err
	}
	if !found {
		return AdviceAccepted{Outcome: AdviceSourceMissing}, nil
	}
	// autoContent is the content made of the advice, recorded on the todo that gets it; blank without a readable result
	autoContent := ""
	reference, err := command.add.HandleWith(ctx, candidate.ID, func(candidateTitle, origin string) (string, string) {
		if content, readable := inbox.AdviceContent(advice.ResultJSON, advice.AnswersJSON, origin); readable {
			autoContent = content
		}
		return inbox.AdviceTodo(advice.ResultJSON, advice.AnswersJSON, origin, candidateTitle)
	})
	var sinkErr *inbox.SinkError
	switch {
	case err == nil:
		return command.record(ctx, id, reference, autoContent, AdviceAdded)
	case errors.As(err, &sinkErr):
		return AdviceAccepted{Outcome: AdviceFailed, Reason: sinkErr.Reason}, nil
	case errors.Is(err, inbox.ErrProcessing), errors.Is(err, inbox.ErrClaimLost):
		return AdviceAccepted{Outcome: AdviceProcessing}, nil
	case errors.Is(err, inbox.ErrRecordNotFound), errors.Is(err, inbox.ErrCandidateNotFound):
		return AdviceAccepted{Outcome: AdviceSourceMissing}, nil
	case errors.Is(err, inbox.ErrAlreadyProcessed):
		return command.adopt(ctx, id, source)
	default:
		slog.ErrorContext(ctx, "could not add the source of an advice", "advice", id, "error", err)
		return AdviceAccepted{Outcome: AdviceFailed, Reason: err.Error()}, nil
	}
}

// candidateOf returns the candidate of the source, made from its raw message when there is none; found is false when
// the message is no longer in the chat file.
func (command *AcceptAdvice) candidateOf(ctx context.Context, source inbox.SourceRef) (inbox.Candidate, bool, error) {
	candidate, err := command.candidates.FindByKey(ctx, source.ChatID, source.ThreadKey, source.MessageID)
	if err == nil {
		return candidate, true, nil
	}
	if !errors.Is(err, inbox.ErrCandidateNotFound) {
		return inbox.Candidate{}, false, err
	}
	var thread *string
	if source.ThreadKey != "" {
		thread = &source.ThreadKey
	}
	record, found, err := command.records.Find(source.ChatID, thread, source.MessageID)
	if err != nil || !found {
		return inbox.Candidate{}, false, err
	}
	candidate, err = command.candidates.Ensure(ctx, inbox.NewCandidateOf(record, inbox.ChatTitleOf(record)), command.now())
	return candidate, err == nil, err
}

// record writes the todo of an add onto the advice; an advice that closed in the meantime has no todo.
func (command *AcceptAdvice) record(ctx context.Context, id int64, reference, autoContent string, outcome AdviceOutcome) (AdviceAccepted, error) {
	written, err := command.advice.SetTodoRef(ctx, id, reference, autoContent, command.now())
	if err != nil {
		return AdviceAccepted{}, err
	}
	if !written {
		return AdviceAccepted{Outcome: AdviceInvalidState}, nil
	}
	return AdviceAccepted{Outcome: outcome, Ref: strings.TrimPrefix(reference, "#")}, nil
}

// adopt takes the todo of a source that was already added from the digest as the todo of the advice.
func (command *AcceptAdvice) adopt(ctx context.Context, id int64, source inbox.SourceRef) (AdviceAccepted, error) {
	candidate, err := command.candidates.FindByKey(ctx, source.ChatID, source.ThreadKey, source.MessageID)
	if err != nil {
		return AdviceAccepted{}, err
	}
	if candidate.TodoRef == nil {
		return AdviceAccepted{Outcome: AdviceInvalidState}, nil
	}
	return command.record(ctx, id, *candidate.TodoRef, "", AdviceAlreadyAdded)
}

// DismissAdvice sets an open advice aside.
type DismissAdvice struct {
	advice     inbox.AdviceRepository
	candidates inbox.CandidateRepository
	now        func() time.Time
}

// NewDismissAdvice creates the command.
func NewDismissAdvice(advice inbox.AdviceRepository, candidates inbox.CandidateRepository, now func() time.Time) *DismissAdvice {
	return &DismissAdvice{advice: advice, candidates: candidates, now: now}
}

// Handle dismisses the advice with reason, nil for reason unknown; inbox.ErrProcessing while an add of its source is in
// progress, inbox.ErrAdviceNotFound or inbox.ErrAdviceInvalidState otherwise.
func (command *DismissAdvice) Handle(ctx context.Context, id int64, reason *inbox.DismissReason) error {
	now := command.now()
	adding, err := command.sourceAdding(ctx, id, now)
	if err != nil {
		return err
	}
	if adding {
		return inbox.ErrProcessing
	}
	return command.advice.Dismiss(ctx, id, reason, now)
}

// sourceAdding is true while an add holds the candidate of the newest inbound message the advice owns.
func (command *DismissAdvice) sourceAdding(ctx context.Context, id int64, now time.Time) (bool, error) {
	source, owned, err := command.advice.LatestOwnedInbound(ctx, id)
	if err != nil || !owned {
		return false, err
	}
	candidate, err := command.candidates.FindByKey(ctx, source.ChatID, source.ThreadKey, source.MessageID)
	if errors.Is(err, inbox.ErrCandidateNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return candidate.Adding(now), nil
}

// SetAdviceKind changes whether an open advice is an action, information or tracked.
type SetAdviceKind struct {
	advice  inbox.AdviceRepository
	records inbox.RecordFinder
	notices AdviceNotices
	now     func() time.Time
}

// NewSetAdviceKind creates the command.
func NewSetAdviceKind(advice inbox.AdviceRepository, records inbox.RecordFinder, notices AdviceNotices, now func() time.Time) *SetAdviceKind {
	return &SetAdviceKind{advice: advice, records: records, notices: notices, now: now}
}

// Handle sets the kind; inbox.ErrAdviceKind, inbox.ErrAdviceNotFound or inbox.ErrAdviceInvalidState otherwise. An
// advice made tracked waits on the sender of its newest owned inbound message for its title, unless it carries a
// tracking already; an advice that is tracked already is left as it is. The delivered notice then shows the new kind.
func (command *SetAdviceKind) Handle(ctx context.Context, id int64, kind inbox.AdviceKind) error {
	if !kind.Valid() {
		return inbox.ErrAdviceKind
	}
	if err := command.set(ctx, id, kind); err != nil {
		return err
	}
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		slog.WarnContext(ctx, "inbox advice notice could not follow the kind", "advice", id, "error", err)
		return nil
	}
	if batch.Open() && batch.ResultJSON != nil {
		command.notices.RewriteNotice(context.WithoutCancel(ctx), batch, inbox.StoredSuggestion(batch.ResultJSON))
	}
	return nil
}

func (command *SetAdviceKind) set(ctx context.Context, id int64, kind inbox.AdviceKind) error {
	now := command.now()
	if kind != inbox.KindTrack {
		return command.advice.SetKind(ctx, id, kind, now)
	}
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		return err
	}
	return startTracking(ctx, command.advice, command.records, batch, now)
}

// startTracking makes an advice tracked: waiting on the sender of its newest owned inbound message, for its title,
// unless it carries a tracking already; the first reminder is FirstRemind of now. An advice that is tracked already is
// left as it is; one that is not open is inbox.ErrAdviceInvalidState. Without records the waiting on is DefaultTracking's.
func startTracking(ctx context.Context, advice inbox.AdviceRepository, records inbox.RecordFinder, batch inbox.AdviceBatch, now time.Time) error {
	if !batch.Open() {
		return inbox.ErrAdviceInvalidState
	}
	if inbox.StoredKind(batch.ResultJSON) == inbox.KindTrack {
		return nil
	}
	start, err := trackingStartOf(ctx, advice, records, batch, now)
	if err != nil {
		return err
	}
	return advice.StartTracking(ctx, batch.ID, start.Tracking, start.RemindAt, now)
}

// trackingStartOf is the tracking startTracking and an adopted proposal start the advice with at now.
func trackingStartOf(ctx context.Context, advice inbox.AdviceRepository, records inbox.RecordFinder, batch inbox.AdviceBatch, now time.Time) (start inbox.TrackingStart, err error) {
	var owned []inbox.SourceRef
	if records != nil {
		if owned, err = advice.OwnedInbound(ctx, batch.ID); err != nil {
			return inbox.TrackingStart{}, err
		}
	}
	var counterparts []int64
	sender := ""
	for index := len(owned) - 1; index >= 0; index-- {
		source := owned[index]
		var thread *string
		if source.ThreadKey != "" {
			thread = &source.ThreadKey
		}
		record, found, err := records.Find(source.ChatID, thread, source.MessageID)
		if err != nil || !found {
			continue
		}
		if sender == "" && record.From != nil {
			sender = *record.From
		}
		counterparts = append(counterparts, record.FromID)
	}
	if batch.SourceChatID > 0 {
		counterparts = append(counterparts, batch.SourceChatID)
	}
	tracking := inbox.DefaultTracking(sender, adviceHeading(batch.ResultJSON))
	if stored := inbox.StoredTracking(batch.ResultJSON); stored != nil {
		if cleaned, err := stored.Clean(); err == nil {
			tracking = cleaned
		}
	}
	started := tracking.Started(now, counterparts)
	return inbox.TrackingStart{Tracking: started, RemindAt: started.FirstRemind(now)}, nil
}

// adviceHeading is the title of a stored result_json, else its summary; empty when it cannot be read.
func adviceHeading(resultJSON *string) string {
	var stored inbox.AdviceAnalysisResult
	if resultJSON == nil || json.Unmarshal([]byte(*resultJSON), &stored) != nil {
		return ""
	}
	return stored.Heading()
}

// SaveAdviceTracking changes whom and what an open tracked advice waits for, and its due date.
type SaveAdviceTracking struct {
	advice inbox.AdviceRepository
	now    func() time.Time
}

// NewSaveAdviceTracking creates the command.
func NewSaveAdviceTracking(advice inbox.AdviceRepository, now func() time.Time) *SaveAdviceTracking {
	return &SaveAdviceTracking{advice: advice, now: now}
}

// AdviceTrackingInput is what the owner edits of a tracking; DueDate is YYYY-MM-DD or empty.
type AdviceTrackingInput struct {
	WaitingOn  string
	WaitingFor string
	DueDate    string
}

// Handle saves the tracking; a due date that changed and lies ahead moves the next reminder to the day after it. The
// errors are inbox.ErrAdviceTracking, inbox.ErrAdviceNotFound, inbox.ErrAdviceInvalidState and database errors.
func (command *SaveAdviceTracking) Handle(ctx context.Context, id int64, input AdviceTrackingInput) (inbox.AdviceTracking, error) {
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		return inbox.AdviceTracking{}, err
	}
	stored := inbox.StoredTracking(batch.ResultJSON)
	if !batch.Open() || inbox.StoredKind(batch.ResultJSON) != inbox.KindTrack || stored == nil {
		return inbox.AdviceTracking{}, inbox.ErrAdviceInvalidState
	}
	edited := *stored
	edited.WaitingOn, edited.WaitingFor, edited.DueDate = input.WaitingOn, input.WaitingFor, input.DueDate
	cleaned, err := edited.Clean()
	if err != nil {
		return inbox.AdviceTracking{}, fmt.Errorf("%w: %s", inbox.ErrAdviceTracking, err.Error())
	}
	now := command.now()
	var remind *time.Time
	if cleaned.DueDate != stored.DueDate {
		if next, later := cleaned.RemindAfterDueChange(now); later {
			remind = &next
		}
	}
	saved, err := command.advice.SaveTracking(ctx, id, cleaned, remind, now)
	if err != nil {
		return inbox.AdviceTracking{}, err
	}
	if !saved {
		return inbox.AdviceTracking{}, inbox.ErrAdviceInvalidState
	}
	return cleaned, nil
}

// RestoreAdvice brings a dismissed advice back.
type RestoreAdvice struct {
	advice    inbox.AdviceRepository
	keyboards AdviceKeyboards
	now       func() time.Time
}

// AdviceKeyboards puts back the keyboard under the delivered notice of an advice; a failure is its own to log.
type AdviceKeyboards interface {
	RestoreKeyboard(ctx context.Context, batch inbox.AdviceBatch)
}

// NewRestoreAdvice creates the command; keyboards may be nil.
func NewRestoreAdvice(advice inbox.AdviceRepository, keyboards AdviceKeyboards, now func() time.Time) *RestoreAdvice {
	return &RestoreAdvice{advice: advice, keyboards: keyboards, now: now}
}

// Handle restores the advice and puts the keyboard of its notice back; inbox.ErrAdviceNotFound or
// inbox.ErrAdviceInvalidState otherwise. A failure to read the restored advice does not fail the restore.
func (command *RestoreAdvice) Handle(ctx context.Context, id int64) error {
	if err := command.advice.Restore(ctx, id, command.now()); err != nil {
		return err
	}
	if command.keyboards == nil {
		return nil
	}
	batch, err := command.advice.Get(ctx, id)
	if err != nil {
		slog.ErrorContext(ctx, "inbox advice restored but could not be read for its notice", "advice", id, "error", err)
		return nil
	}
	command.keyboards.RestoreKeyboard(ctx, batch)
	return nil
}
