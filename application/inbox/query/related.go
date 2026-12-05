package query

import (
	"cmp"
	"context"
	"encoding/json"
	"strings"
	"time"

	"telebrain/domain/inbox"
	"telebrain/domain/memory"
)

// maxRelated is the limit of each of the two related lists.
const maxRelated = 3

// AllMemories lists every long-term memory.
type AllMemories interface {
	ListAll(ctx context.Context) ([]memory.Memory, error)
}

// RelatedMemory is a memory that resembles the memo of an advice, and why.
type RelatedMemory struct {
	memory.Memory
	Expired bool
	Reason  string
}

// Related are the memories and the other advice that have something to do with an advice.
type Related struct {
	Memories []RelatedMemory
	Advice   []inbox.RelatedCard
}

// RelatedAdvice finds what is related to an advice.
type RelatedAdvice struct {
	advice   inbox.AdviceRepository
	memories AllMemories
	now      func() time.Time
}

// NewRelatedAdvice creates the query; now is time.Now in production.
func NewRelatedAdvice(advice inbox.AdviceRepository, memories AllMemories, now func() time.Time) *RelatedAdvice {
	return &RelatedAdvice{advice: advice, memories: memories, now: now}
}

// Handle returns up to 3 memories, of any scope and expired ones included, and up to 3 delivered advice that are still
// kept; inbox.ErrAdviceNotFound when the advice does not exist.
func (query *RelatedAdvice) Handle(ctx context.Context, id int64) (Related, error) {
	batch, err := query.advice.Get(ctx, id)
	if err != nil {
		return Related{}, err
	}
	memories, err := query.memories.ListAll(ctx)
	if err != nil {
		return Related{}, err
	}
	delivered, err := query.advice.ListDelivered(ctx)
	if err != nil {
		return Related{}, err
	}
	target, today := memoTarget(batch), memory.Today(query.now())
	related := Related{Advice: inbox.RelatedCards(batch, delivered, maxRelated)}
	for _, found := range memory.Similar(target, memories, maxRelated) {
		var reasons []string
		if target.Tag != "" && found.Tag == target.Tag {
			reasons = append(reasons, "同標籤")
		}
		if memory.SharedBigrams(target.DisplayTitle(), found.DisplayTitle()) > 0 {
			reasons = append(reasons, "標題相近")
		}
		related.Memories = append(related.Memories, RelatedMemory{Memory: found, Expired: found.Expired(today), Reason: strings.Join(reasons, "、")})
	}
	return related, nil
}

// memoTarget is what memories are compared with: the memo of the advice, or without one its summary as the title; a
// missing tag is the one the advice would give a memo.
func memoTarget(batch inbox.AdviceBatch) memory.Memory {
	var result inbox.AdviceAnalysisResult
	if batch.ResultJSON != nil && json.Unmarshal([]byte(*batch.ResultJSON), &result) == nil && result.Memo != nil {
		return memory.Memory{Title: result.Memo.Title, Content: result.Memo.Content, Tag: cmp.Or(result.Memo.Tag, batch.MemoTag())}
	}
	return memory.Memory{Title: inbox.SummaryOf(batch), Tag: batch.MemoTag()}
}
