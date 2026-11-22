// Package query holds the read use cases of the inbox: the listing of the panel.
package query

import (
	"context"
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

// Listing is what the inbox panel shows.
type Listing struct {
	// Enabled is false while the inbox is not configured; the rest is then empty.
	Enabled      bool
	LastDigestAt *time.Time
	NextDigestAt *time.Time
	// PendingCount counts the listed candidates that are not expired.
	PendingCount int
	Candidates   []ListedCandidate
}

// ListInbox lists the pending candidates and the digest times.
type ListInbox struct {
	settings   settingsdomain.Repository
	candidates inbox.CandidateRepository
	state      inbox.DigestStateRepository
	now        func() time.Time
}

// NewListInbox creates the query; now is time.Now in production.
func NewListInbox(settings settingsdomain.Repository, candidates inbox.CandidateRepository, state inbox.DigestStateRepository, now func() time.Time) *ListInbox {
	return &ListInbox{settings: settings, candidates: candidates, state: state, now: now}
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
	listing.NextDigestAt = inbox.NextDigestTime(now, config.Scheduler.Timezone, config.Inbox.DigestTimes)
	pending, err := query.candidates.ListPending(ctx)
	if err != nil {
		return Listing{}, err
	}
	for _, candidate := range pending {
		expired := now.Sub(candidate.CreatedAt) > inbox.ExpiredAfter
		listing.Candidates = append(listing.Candidates, ListedCandidate{Candidate: candidate, Expired: expired})
		if !expired {
			listing.PendingCount++
		}
	}
	return listing, nil
}
