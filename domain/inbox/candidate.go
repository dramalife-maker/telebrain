package inbox

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
)

// ClaimLease is how long a claimed candidate stays reserved for the add that claimed it; it is longer than the longest
// call to a todo destination.
const ClaimLease = 5 * time.Minute

// ExpiredAfter is the age after which a pending candidate is shown as expired and no longer counted.
const ExpiredAfter = 7 * 24 * time.Hour

// maxCandidateText and MaxCandidateTitle are the longest candidate text and title in characters.
const (
	maxCandidateText  = 500
	MaxCandidateTitle = 40
)

// CandidateStatus is the processing state of a candidate.
type CandidateStatus string

// Candidate states.
const (
	Pending   CandidateStatus = "pending"
	Captured  CandidateStatus = "captured"
	Dismissed CandidateStatus = "dismissed"
)

// Errors of the candidate actions.
var (
	// ErrCandidateNotFound is an action on a candidate that does not exist.
	ErrCandidateNotFound = errors.New("candidate not found")
	// ErrAlreadyProcessed is an action on a candidate that is no longer pending.
	ErrAlreadyProcessed = errors.New("candidate already processed")
	// ErrProcessing is an action on a candidate whose add is in progress.
	ErrProcessing = errors.New("candidate is being processed")
	// ErrNotDismissed is a restore of a candidate that is not dismissed.
	ErrNotDismissed = errors.New("candidate is not dismissed")
	// ErrClaimLost is the end of an add whose claim expired and was taken by another add.
	ErrClaimLost = errors.New("candidate claim was lost")
)

// Candidate is a message the digest proposed to add to the todos.
type Candidate struct {
	ID     int64
	ChatID int64
	// ThreadKey is the forum topic as a decimal string, "" outside topics.
	ThreadKey   string
	MessageID   int64
	Label       string
	ChatTitle   *string
	ThreadTitle *string
	// Title is what there is to do, as the classifier put it; nil without one.
	Title       *string
	MessageDate *time.Time
	Text        string
	Status      CandidateStatus
	TodoRef     *string
	// ClaimedAt is the start of the add in progress; only a pending candidate has one.
	ClaimedAt *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Adding is true while an add of the pending candidate holds a claim that has not passed ClaimLease at now.
func (candidate Candidate) Adding(now time.Time) bool {
	return candidate.Status == Pending && candidate.ClaimedAt != nil && now.Sub(*candidate.ClaimedAt) < ClaimLease
}

// Thread is the topic of the candidate; nil outside topics.
func (candidate Candidate) Thread() *string {
	if candidate.ThreadKey == "" {
		return nil
	}
	return &candidate.ThreadKey
}

// NewCandidate is a candidate a digest run found.
type NewCandidate struct {
	ChatID      int64
	ThreadKey   string
	MessageID   int64
	Label       string
	ChatTitle   *string
	ThreadTitle *string
	// Title is what there is to do; nil without one.
	Title       *string
	MessageDate *time.Time
	Text        string
}

// NewCandidateOf is the candidate of a captured message; chatTitle names its chat in the label.
func NewCandidateOf(record Record, chatTitle string) NewCandidate {
	found := NewCandidate{
		ChatID: record.ChatID, ThreadKey: record.ThreadKey(), MessageID: record.MessageID, Label: CandidateLabel(record, chatTitle),
		ChatTitle: &chatTitle, ThreadTitle: record.ThreadTitle,
	}
	if record.Text != nil {
		found.Text = *record.Text
	}
	if at, err := time.Parse(time.RFC3339, record.Date); err == nil {
		found.MessageDate = &at
	}
	return found
}

// Normalized is the candidate as it may be stored: the text cut to 500 characters, blank chat and topic names removed
// and the title on one line of at most 40 characters, nil when nothing is left of it.
func (candidate NewCandidate) Normalized() NewCandidate {
	candidate.Text = truncateText(candidate.Text, maxCandidateText)
	candidate.ChatTitle = nonBlank(candidate.ChatTitle)
	candidate.ThreadTitle = nonBlank(candidate.ThreadTitle)
	candidate.Title = cleanCandidateTitle(candidate.Title)
	return candidate
}

// cleanCandidateTitle turns every control and space character into a space, trims and cuts the title.
func cleanCandidateTitle(title *string) *string {
	if title == nil {
		return nil
	}
	line := strings.TrimSpace(strings.Map(func(character rune) rune {
		if unicode.IsControl(character) || unicode.IsSpace(character) {
			return ' '
		}
		return character
	}, *title))
	line = truncateText(line, MaxCandidateTitle)
	return nonBlank(&line)
}

func truncateText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func nonBlank(text *string) *string {
	if text == nil {
		return nil
	}
	trimmed := trimBlank(*text)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// DigestRun is what a finished digest run records.
type DigestRun struct {
	Candidates []NewCandidate
	// End is the new watermark: the end of the window the run covered.
	End time.Time
	// At is when the run records its result.
	At time.Time
}

// CandidateRepository stores the candidates and the digest watermark.
type CandidateRepository interface {
	// Get returns a candidate; ErrCandidateNotFound when there is none.
	Get(ctx context.Context, id int64) (Candidate, error)
	// Ensure returns the candidate of a message, inserting it as pending when there is none; an existing candidate is
	// returned as it is.
	Ensure(ctx context.Context, candidate NewCandidate, now time.Time) (Candidate, error)
	// FindByKey returns the candidate of a message; ErrCandidateNotFound when there is none.
	FindByKey(ctx context.Context, chatID int64, threadKey string, messageID int64) (Candidate, error)
	// ListPending returns the pending candidates, newest first.
	ListPending(ctx context.Context) ([]Candidate, error)
	// SaveDigest upserts the candidates and moves the watermark to the end of the window in one transaction. An
	// existing candidate keeps its status, todo reference, claim and creation time.
	SaveDigest(ctx context.Context, run DigestRun) error
	// Claim reserves a pending candidate for an add and returns the claim time that identifies the claim. It fails
	// with ErrCandidateNotFound, ErrAlreadyProcessed, or ErrProcessing while another claim is live.
	Claim(ctx context.Context, id int64, now time.Time) (time.Time, error)
	// Complete ends the claim of an add that succeeded: the candidate becomes captured with the todo reference. It
	// fails with ErrClaimLost when the claim is no longer the one given.
	Complete(ctx context.Context, id int64, claim time.Time, todoRef string, now time.Time) error
	// Release gives up the claim of an add that failed; the candidate stays pending. It does nothing when the claim
	// is no longer the one given.
	Release(ctx context.Context, id int64, claim time.Time) error
	// Dismiss turns a pending candidate without a live claim into dismissed; the errors are those of Claim.
	Dismiss(ctx context.Context, id int64, now time.Time) error
	// Restore turns a dismissed candidate back into pending; ErrCandidateNotFound or ErrNotDismissed otherwise.
	Restore(ctx context.Context, id int64, now time.Time) error
	// DeleteProcessedBefore deletes the captured and dismissed candidates last updated before cutoff.
	DeleteProcessedBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// DigestStateRepository stores the digest watermark.
type DigestStateRepository interface {
	// LastEnd is the end of the last digest, or nil when there was none.
	LastEnd(ctx context.Context) (*time.Time, error)
	// ImportOnce stores the watermark the first time it is called and reports whether it did; later calls change
	// nothing.
	ImportOnce(ctx context.Context, lastEnd *time.Time) (bool, error)
}

// ConfirmEntry is one candidate of a confirmation list.
type ConfirmEntry struct {
	ChatID    int64
	ThreadID  *string
	MessageID int64
	// Text is the numbered entry text of the list message.
	Text string
}

// ConfirmList is the message the digest sends to the home chat: a header and one entry per candidate.
type ConfirmList struct {
	Header  string
	Entries []ConfirmEntry
}
