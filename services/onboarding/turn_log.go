// Package onboarding keeps the state of the next-steps checklist that no database table holds.
package onboarding

import (
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"sync"

	onboardingdomain "telebrain/domain/onboarding"
)

// ReplyMarkerSuffix is appended to the database path to name the file that records the first delivered reply.
const ReplyMarkerSuffix = ".brain-replied"

const (
	// maxReasonRunes bounds the failure reason the console is given.
	maxReasonRunes = 500
	markerFileMode = 0o600
)

// TurnLog records the outcome of the brain turns. That a reply was ever delivered outlives the process in the
// marker file; the latest failure does not.
type TurnLog struct {
	markerPath string

	mutex sync.Mutex
	turns onboardingdomain.BrainTurns
}

var _ onboardingdomain.TurnRecorder = (*TurnLog)(nil)

// NewTurnLog reads the state of the marker file at markerPath.
func NewTurnLog(markerPath string) *TurnLog {
	_, err := os.Stat(markerPath)
	return &TurnLog{markerPath: markerPath, turns: onboardingdomain.BrainTurns{HasReplied: err == nil}}
}

// RecordReply implements onboarding.TurnRecorder. A marker that cannot be written is logged; the reply then counts
// until the process ends.
func (log *TurnLog) RecordReply() {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	if !log.turns.HasReplied {
		if err := os.WriteFile(log.markerPath, nil, markerFileMode); err != nil {
			slog.Warn("could not record the first brain reply", "error", err)
		}
	}
	log.turns = onboardingdomain.BrainTurns{HasReplied: true}
}

// RecordFailure implements onboarding.TurnRecorder.
func (log *TurnLog) RecordFailure(agent, reason string) {
	if runes := []rune(reason); len(runes) > maxReasonRunes {
		reason = string(runes[:maxReasonRunes]) + "…"
	}
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.turns.Failure, log.turns.FailedAgent = reason, agent
}

// Turns returns the current state.
func (log *TurnLog) Turns() onboardingdomain.BrainTurns {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	return log.turns
}

// Reset forgets every recorded turn and removes the marker file, as a new first start asks.
func (log *TurnLog) Reset() {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.turns = onboardingdomain.BrainTurns{}
	if err := os.Remove(log.markerPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("could not remove the record of the first brain reply", "error", err)
	}
}
