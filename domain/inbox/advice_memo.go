package inbox

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/memory"
)

// AdviceKind says what an advice asks of the operator.
type AdviceKind string

// Kinds of an advice; a stored result without one is an action.
const (
	KindAction AdviceKind = "action"
	// KindFYI is information to remember that needs no response or action.
	KindFYI AdviceKind = "fyi"
)

// Valid reports whether the kind is action, fyi or track.
func (kind AdviceKind) Valid() bool {
	return kind == KindAction || kind == KindFYI || kind == KindTrack
}

// AdviceMemo is the long-term memory an advice proposes to keep; nothing is remembered until the operator saves it.
type AdviceMemo struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	// Tag and ExpiresAt are empty when absent; ExpiresAt is a YYYY-MM-DD day in Taiwan.
	Tag       string `json:"tag,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

// Clean returns the memo trimmed by the long-term memory rules, or the memory error of the rule it breaks.
func (memo AdviceMemo) Clean() (AdviceMemo, error) {
	changes, err := memory.Changes{Content: &memo.Content, Title: &memo.Title, Tag: &memo.Tag, ExpiresAt: &memo.ExpiresAt}.Clean()
	if err != nil {
		return AdviceMemo{}, fmt.Errorf("memo：%w", err)
	}
	return AdviceMemo{Title: *changes.Title, Content: *changes.Content, Tag: *changes.Tag, ExpiresAt: *changes.ExpiresAt}, nil
}

// MemoTag is the tag a memo of the batch takes when it has none: the source topic title, else the source chat title,
// cut to memory.MaxTagChars; empty when neither is known.
func (batch AdviceBatch) MemoTag() string {
	for _, title := range []*string{batch.SourceThreadTitle, batch.SourceChatTitle} {
		if text, known := DisplayTitle(title); known {
			return strings.TrimSpace(takeRunes(text, memory.MaxTagChars))
		}
	}
	return ""
}

// KeepKindAndMemo takes the kind, memo and tracking of the stored resultJSON, except a kind or tracking the result
// already carries: a re-evaluation changes the kind only to or from track, and the tracking only of a tracked advice.
// System fields of the stored tracking stay on a tracking the result carries; a result of another kind than track
// carries the stored tracking as it is, unread until the advice is tracked again.
func (r *AdviceAnalysisResult) KeepKindAndMemo(resultJSON *string) {
	kind, tracking := r.Kind, r.Tracking
	r.Kind, r.Memo, r.Tracking = "", nil, nil
	var stored AdviceAnalysisResult
	if resultJSON != nil && json.Unmarshal([]byte(*resultJSON), &stored) == nil {
		r.Kind, r.Memo, r.Tracking = stored.Kind, stored.Memo, stored.Tracking
	}
	storedTracking := r.Tracking
	if kind != "" {
		r.Kind = kind
	}
	if tracking != nil {
		merged := *tracking
		if r.Tracking != nil {
			merged.Since, merged.CounterpartIDs, merged.Seen = r.Tracking.Since, r.Tracking.CounterpartIDs, r.Tracking.Seen
		}
		r.Tracking = &merged
	}
	if r.Kind != KindTrack {
		r.Tracking = storedTracking
	}
}

// MemoSave is a memo the operator confirmed; ReplaceID names the memory it takes the place of.
type MemoSave struct {
	Memo      AdviceMemo
	ReplaceID *int64
}

// SavedMemo is what saving a memo wrote: the memory and its scope, and whether the advice was dismissed with it.
type SavedMemo struct {
	MemoryID  int64
	Scope     memory.Scope
	Dismissed bool
}

// MemoStore writes the memo of an advice into the long-term memory.
type MemoStore interface {
	// SaveMemo writes a cleaned memo, sourced from the advice, and dismisses an advice of kind fyi, all or nothing.
	// Without ReplaceID it adds a global memory; with it that memory takes the memo and keeps its scope. The errors are
	// ErrAdviceNotFound, ErrAdviceInvalidState, memory.ErrNotFound, memory.ErrAtLimit and database errors.
	SaveMemo(ctx context.Context, adviceID int64, save MemoSave, now time.Time) (SavedMemo, error)
}
