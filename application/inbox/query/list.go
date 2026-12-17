// Package query holds the read use cases of the inbox: the listing of the panel.
package query

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"telebrain/domain/inbox"
	"telebrain/domain/memory"
	settingsdomain "telebrain/domain/settings"
)

// ListedCandidate is a pending candidate with whether it is old enough to count as expired.
type ListedCandidate struct {
	inbox.Candidate
	Expired bool
}

// ListedAdvice is a delivered advice that is neither dismissed nor resolved, with its suggestion and whether it is old
// enough to count as expired; a tracked advice never is.
type ListedAdvice struct {
	inbox.AdviceBatch
	// Suggestion is the structured suggestion; the zero value when the stored result cannot be read.
	Suggestion inbox.AdviceAnalysisResult
	Expired    bool
	// Memories are the long-term memories saved from the advice, ids ascending.
	Memories []memory.Memory
	// AutoAsked is how many automatic questions were sent for the advice.
	AutoAsked int
	// Waiting is true while the finished conversation of an automatically answered advice waits for the owner.
	Waiting bool
}

// SavedMemories finds the memories saved from advice.
type SavedMemories interface {
	ListBySourceAdvice(ctx context.Context, adviceIDs []int64) ([]memory.Memory, error)
}

// Listing is what the inbox panel shows.
type Listing struct {
	// Enabled is false while the inbox is not configured; the rest is then empty.
	Enabled      bool
	LastDigestAt *time.Time
	NextDigestAt *time.Time
	// PendingCount counts the listed candidates and advice that are not expired, without the advice added to todos and
	// the tracked advice.
	PendingCount int
	// Candidates are the pending candidates no advice owns.
	Candidates []ListedCandidate
	Advice     []ListedAdvice
}

// ListInbox lists the pending candidates and the digest times.
type ListInbox struct {
	settings   settingsdomain.Repository
	candidates inbox.CandidateRepository
	state      inbox.DigestStateRepository
	advice     inbox.AdviceRepository
	memories   SavedMemories
	autoCounts inbox.AutoSendCounts
	now        func() time.Time
}

// WithAutoCounts makes the listing say how many automatic questions each advice got.
func (query *ListInbox) WithAutoCounts(counts inbox.AutoSendCounts) *ListInbox {
	query.autoCounts = counts
	return query
}

// NewListInbox creates the query; now is time.Now in production.
func NewListInbox(settings settingsdomain.Repository, candidates inbox.CandidateRepository, state inbox.DigestStateRepository, advice inbox.AdviceRepository, memories SavedMemories, now func() time.Time) *ListInbox {
	return &ListInbox{settings: settings, candidates: candidates, state: state, advice: advice, memories: memories, now: now}
}

// Enabled reports whether the settings configure the user client the inbox is fed from.
func (query *ListInbox) Enabled(ctx context.Context) (bool, error) {
	_, enabled, err := query.config(ctx)
	return enabled, err
}

func (query *ListInbox) config(ctx context.Context) (settingsdomain.Config, bool, error) {
	result, err := query.settings.Load(ctx)
	if err != nil {
		return settingsdomain.Config{}, false, fmt.Errorf("load settings: %w", err)
	}
	enabled := result.State == settingsdomain.LoadStateLoaded && result.Config.Inbox.UserClientConfigured
	return result.Config, enabled, nil
}

// Handle returns the listing, newest candidate first; a candidate older than seven days is expired.
func (query *ListInbox) Handle(ctx context.Context) (Listing, error) {
	config, enabled, err := query.config(ctx)
	if err != nil || !enabled {
		return Listing{}, err
	}
	now := query.now()
	listing := Listing{Enabled: true}
	if listing.LastDigestAt, err = query.state.LastEnd(ctx); err != nil {
		return Listing{}, err
	}
	listing.NextDigestAt = inbox.NextDigestTime(now, config.Inbox.DigestTimes)
	pending, err := query.candidates.ListPending(ctx)
	if err != nil {
		return Listing{}, err
	}
	surfaced, err := query.advice.SurfacedSources(ctx)
	if err != nil {
		return Listing{}, err
	}
	for _, candidate := range pending {
		if _, owned := surfaced[inbox.SourceRef{ChatID: candidate.ChatID, ThreadKey: candidate.ThreadKey, MessageID: candidate.MessageID}]; owned {
			continue
		}
		expired := now.Sub(candidate.CreatedAt) > inbox.ExpiredAfter
		listing.Candidates = append(listing.Candidates, ListedCandidate{Candidate: candidate, Expired: expired})
		if !expired {
			listing.PendingCount++
		}
	}
	active, err := query.advice.ListActive(ctx)
	if err != nil {
		return Listing{}, err
	}
	for _, batch := range active {
		listed := ListedAdvice{AdviceBatch: batch, Expired: batch.SentAt != nil && now.Sub(*batch.SentAt) > inbox.ExpiredAfter}
		if batch.ResultJSON != nil {
			if err := json.Unmarshal([]byte(*batch.ResultJSON), &listed.Suggestion); err != nil {
				listed.Suggestion = inbox.AdviceAnalysisResult{}
			}
		}
		tracked := listed.Suggestion.Kind == inbox.KindTrack
		if tracked {
			listed.Expired = false
		}
		listing.Advice = append(listing.Advice, listed)
		// an advice added to todos is followed by its todo; a tracked advice waits on someone else
		if !listed.Expired && !batch.HasTodo() && !tracked {
			listing.PendingCount++
		}
	}
	if err := query.attachMemories(ctx, listing.Advice); err != nil {
		return Listing{}, err
	}
	if err := query.attachAutoAsked(ctx, listing.Advice); err != nil {
		return Listing{}, err
	}
	if err := query.attachAwaitingOwner(ctx, listing.Advice); err != nil {
		return Listing{}, err
	}
	return listing, nil
}

// attachAwaitingOwner marks the listed advice that wait for the owner; an advice added to todos is followed by its todo.
func (query *ListInbox) attachAwaitingOwner(ctx context.Context, listed []ListedAdvice) error {
	var ids []int64
	for _, advice := range listed {
		if advice.AwaitingOwner() && !advice.HasTodo() {
			ids = append(ids, advice.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	waiting, err := query.advice.ListAwaitingOwner(ctx, ids)
	if err != nil {
		return err
	}
	for index := range listed {
		listed[index].Waiting = waiting[listed[index].ID] && !listed[index].HasTodo()
	}
	return nil
}

// attachMemories reads the memories saved from the listed advice in one lookup.
func (query *ListInbox) attachMemories(ctx context.Context, listed []ListedAdvice) error {
	if len(listed) == 0 {
		return nil
	}
	ids := make([]int64, len(listed))
	for index, advice := range listed {
		ids[index] = advice.ID
	}
	saved, err := query.memories.ListBySourceAdvice(ctx, ids)
	if err != nil {
		return err
	}
	for _, one := range saved {
		index := slices.Index(ids, *one.SourceAdviceID)
		listed[index].Memories = append(listed[index].Memories, one)
	}
	return nil
}

// attachAutoAsked reads how many automatic questions each listed advice got, in one lookup.
func (query *ListInbox) attachAutoAsked(ctx context.Context, listed []ListedAdvice) error {
	if query.autoCounts == nil || len(listed) == 0 {
		return nil
	}
	ids := make([]int64, len(listed))
	for index, advice := range listed {
		ids[index] = advice.ID
	}
	counts, err := query.autoCounts.AutoSentByAdvice(ctx, ids)
	if err != nil {
		return err
	}
	for index := range listed {
		listed[index].AutoAsked = counts[listed[index].ID]
	}
	return nil
}
