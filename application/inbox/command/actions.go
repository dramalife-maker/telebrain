// Package command holds the inbox use cases that change candidates: add to the todos, dismiss and restore.
package command

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/inbox"
)

// reasonNoReference is the failure of a destination that answers without a reference.
const reasonNoReference = "todo 未回傳 ref"

// AddCandidate adds a candidate to the todos through the todo destination.
type AddCandidate struct {
	candidates inbox.CandidateRepository
	records    inbox.RecordFinder
	sink       inbox.TodoSink
	now        func() time.Time
}

// NewAddCandidate creates the command; now is time.Now in production.
func NewAddCandidate(candidates inbox.CandidateRepository, records inbox.RecordFinder, sink inbox.TodoSink, now func() time.Time) *AddCandidate {
	return &AddCandidate{candidates: candidates, records: records, sink: sink, now: now}
}

// Handle adds the candidate with the content of its message as the todo; see HandleWith.
func (command *AddCandidate) Handle(ctx context.Context, id int64) (string, error) {
	return command.HandleWith(ctx, id, func(origin string) (string, string) { return inbox.TodoTitle(origin), origin })
}

// HandleWith claims the candidate, calls the destination without holding anything in the database, and then completes
// the claim with the returned reference or releases it. compose makes the title and content of the todo from origin,
// the TodoContent of the message. It returns the reference of the todo. The errors are those of
// inbox.CandidateRepository.Claim, inbox.ErrRecordNotFound, a *inbox.SinkError when the destination failed (the
// candidate stays pending) and database errors.
func (command *AddCandidate) HandleWith(ctx context.Context, id int64, compose func(origin string) (title, content string)) (string, error) {
	candidate, err := command.candidates.Get(ctx, id)
	if err != nil {
		return "", err
	}
	if candidate.Status != inbox.Pending {
		return "", inbox.ErrAlreadyProcessed
	}
	record, found, err := command.records.Find(candidate.ChatID, candidate.Thread(), candidate.MessageID)
	if err != nil {
		return "", fmt.Errorf("read the inbox record: %w", err)
	}
	if !found {
		return "", inbox.ErrRecordNotFound
	}

	claim, err := command.candidates.Claim(ctx, id, command.now())
	if err != nil {
		return "", err
	}
	title, content := compose(inbox.TodoContent(record, chatTitleOf(record), threadTitleOf(record)))
	reference, sinkErr := command.sink.Add(ctx, record, title, content)
	if sinkErr == nil && strings.TrimSpace(reference) == "" {
		sinkErr = errors.New(reasonNoReference)
	}
	if sinkErr != nil {
		releaseErr := command.candidates.Release(context.WithoutCancel(ctx), id, claim)
		return "", errors.Join(&inbox.SinkError{Reason: sinkErr.Error()}, releaseErr)
	}
	if err := command.candidates.Complete(ctx, id, claim, strings.TrimSpace(reference), command.now()); err != nil {
		return "", err
	}
	return strings.TrimSpace(reference), nil
}

// HandleByKey is Handle for the message a confirmation button names; ErrCandidateNotFound when it has no candidate.
func (command *AddCandidate) HandleByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) (string, error) {
	candidate, err := command.candidates.FindByKey(ctx, chatID, threadKey, messageID)
	if err != nil {
		return "", err
	}
	return command.Handle(ctx, candidate.ID)
}

func chatTitleOf(record inbox.Record) string {
	if record.ChatTitle != nil {
		return *record.ChatTitle
	}
	return fmt.Sprint(record.ChatID)
}

func threadTitleOf(record inbox.Record) string {
	if record.ThreadTitle != nil {
		return *record.ThreadTitle
	}
	return "—"
}

// DismissCandidate sets a pending candidate aside.
type DismissCandidate struct {
	candidates inbox.CandidateRepository
	now        func() time.Time
}

// NewDismissCandidate creates the command.
func NewDismissCandidate(candidates inbox.CandidateRepository, now func() time.Time) *DismissCandidate {
	return &DismissCandidate{candidates: candidates, now: now}
}

// Handle dismisses the candidate; it is refused with inbox.ErrProcessing while an add holds a live claim.
func (command *DismissCandidate) Handle(ctx context.Context, id int64) error {
	return command.candidates.Dismiss(ctx, id, command.now())
}

// HandleByKey is Handle for the message a confirmation button names.
func (command *DismissCandidate) HandleByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) error {
	candidate, err := command.candidates.FindByKey(ctx, chatID, threadKey, messageID)
	if err != nil {
		return err
	}
	return command.Handle(ctx, candidate.ID)
}

// RestoreCandidate brings a dismissed candidate back.
type RestoreCandidate struct {
	candidates inbox.CandidateRepository
	now        func() time.Time
}

// NewRestoreCandidate creates the command.
func NewRestoreCandidate(candidates inbox.CandidateRepository, now func() time.Time) *RestoreCandidate {
	return &RestoreCandidate{candidates: candidates, now: now}
}

// Handle restores the candidate; inbox.ErrNotDismissed when it is in another state.
func (command *RestoreCandidate) Handle(ctx context.Context, id int64) error {
	return command.candidates.Restore(ctx, id, command.now())
}
