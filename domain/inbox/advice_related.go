package inbox

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"

	"telebrain/domain/memory"
)

// Statuses of a related advice as the console names them.
const (
	cardPending = "待處理"
	cardInTodos = "已轉待辦"
	cardHandled = "已處理"
)

// minimumCardScore is the lowest score of a related advice.
const minimumCardScore = 2

// RelatedCard is another advice that has something to do with one, and why.
type RelatedCard struct {
	ID int64
	// Title is the displayed title of the advice: its title, or its summary when it has none.
	Title   string
	Summary string
	Status  string
	Reason  string
}

// SummaryOf is the summary of a stored result; empty when there is none to read.
func SummaryOf(batch AdviceBatch) string {
	var result struct {
		Summary string `json:"summary"`
	}
	if batch.ResultJSON != nil {
		_ = json.Unmarshal([]byte(*batch.ResultJSON), &result)
	}
	return result.Summary
}

// headingOf is the displayed title of a stored result; empty when there is none to read.
func headingOf(batch AdviceBatch) string {
	var result AdviceAnalysisResult
	return result.WithStoredTitle(batch.ResultJSON).orSummary(SummaryOf(batch))
}

// orSummary is the title of the result, or summary when it has none.
func (r AdviceAnalysisResult) orSummary(summary string) string {
	r.Summary = summary
	return r.Heading()
}

// RelatedCards returns up to limit of the others related to target, by score and then id, both descending. The same
// source chat and topic scores 2, the same chat only 1, and every distinct character bigram the summaries share 1.
// The target itself is left out.
func RelatedCards(target AdviceBatch, others []AdviceBatch, limit int) []RelatedCard {
	type scored struct {
		card  RelatedCard
		score int
	}
	summary := SummaryOf(target)
	var found []scored
	for _, other := range others {
		if other.ID == target.ID {
			continue
		}
		score, reasons := 0, []string{}
		switch {
		case other.SourceChatID != target.SourceChatID:
		case other.SourceThreadKey == target.SourceThreadKey:
			score, reasons = 2, append(reasons, "同話題")
		default:
			score, reasons = 1, append(reasons, "同群組")
		}
		otherSummary := SummaryOf(other)
		if shared := memory.SharedBigrams(summary, otherSummary); shared > 0 {
			score, reasons = score+shared, append(reasons, "內容相近")
		}
		if score < minimumCardScore {
			continue
		}
		status := cardPending
		switch {
		case other.DismissedAt != nil || other.ResolvedAt != nil:
			status = cardHandled
		case other.TodoRef != nil:
			status = cardInTodos
		}
		found = append(found, scored{RelatedCard{ID: other.ID, Title: headingOf(other), Summary: otherSummary, Status: status, Reason: strings.Join(reasons, "、")}, score})
	}
	slices.SortFunc(found, func(left, right scored) int {
		return cmp.Or(cmp.Compare(right.score, left.score), cmp.Compare(right.card.ID, left.card.ID))
	})
	cards := make([]RelatedCard, 0, min(limit, len(found)))
	for _, one := range found[:min(limit, len(found))] {
		cards = append(cards, one.card)
	}
	return cards
}
