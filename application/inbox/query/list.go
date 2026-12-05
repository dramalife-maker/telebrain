// Package query holds the read use cases of the inbox: the listing of the panel.
package query

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
)

// ListedCandidate is a pending candidate with whether it is old enough to count as expired.
type ListedCandidate struct {
	inbox.Candidate
	Expired bool
}

// ListedAdvice is a delivered advice that is neither dismissed nor resolved, with its suggestion and whether it is old
// enough to count as expired.
type ListedAdvice struct {
	inbox.AdviceBatch
	// Suggestion is the structured suggestion; the zero value when the stored result cannot be read.
	Suggestion inbox.AdviceAnalysisResult
	Expired    bool
}

// Listing is what the inbox panel shows.
type Listing struct {
	// Enabled is false while the inbox is not configured; the rest is then empty.
	Enabled      bool
	LastDigestAt *time.Time
	NextDigestAt *time.Time
	// PendingCount counts the listed candidates and advice that are not expired, without the advice added to todos.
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
	now        func() time.Time
}

// NewListInbox creates the query; now is time.Now in production.
func NewListInbox(settings settingsdomain.Repository, candidates inbox.CandidateRepository, state inbox.DigestStateRepository, advice inbox.AdviceRepository, now func() time.Time) *ListInbox {
	return &ListInbox{settings: settings, candidates: candidates, state: state, advice: advice, now: now}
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
		listing.Advice = append(listing.Advice, listed)
		// an advice added to todos is followed by its todo
		if !listed.Expired && batch.TodoRef == nil {
			listing.PendingCount++
		}
	}
	return listing, nil
}
