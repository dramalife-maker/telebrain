package query

import (
	"context"
	"encoding/json"

	"telebrain/domain/inbox"
)

// AdviceReading is an advice as a reader outside the console gets it: what the analysis wrote, never the input it was
// made from.
type AdviceReading struct {
	ID        int64
	Status    inbox.AdviceStatus
	Dismissed bool
	Resolved  bool
	// ChatTitle and ThreadTitle name where the advice came from; nil when unknown.
	ChatTitle   *string
	ThreadTitle *string
	// Suggestion is the zero value when there is no readable result.
	Suggestion inbox.AdviceAnalysisResult
	TodoIDs    []int64
}

// ReadAdvice reads advice for a reader outside the console.
type ReadAdvice struct {
	advice inbox.AdviceRepository
	links  inbox.TodoAdvice
}

// NewReadAdvice creates the query.
func NewReadAdvice(advice inbox.AdviceRepository, links inbox.TodoAdvice) *ReadAdvice {
	return &ReadAdvice{advice: advice, links: links}
}

// Get reads one advice, whatever its state; inbox.ErrAdviceNotFound when there is none.
func (query *ReadAdvice) Get(ctx context.Context, id int64) (AdviceReading, error) {
	batch, err := query.advice.Get(ctx, id)
	if err != nil {
		return AdviceReading{}, err
	}
	reading := AdviceReading{
		ID: batch.ID, Status: batch.Status, Dismissed: batch.DismissedAt != nil, Resolved: batch.ResolvedAt != nil,
		ChatTitle: batch.SourceChatTitle, ThreadTitle: batch.SourceThreadTitle, TodoIDs: batch.TodoIDs,
	}
	if batch.ResultJSON != nil && json.Unmarshal([]byte(*batch.ResultJSON), &reading.Suggestion) != nil {
		reading.Suggestion = inbox.AdviceAnalysisResult{}
	}
	return reading, nil
}

// OfTodo lists the ids of the advice a todo is linked to, ascending.
func (query *ReadAdvice) OfTodo(ctx context.Context, todoID int64) ([]int64, error) {
	return query.links.AdviceIDsOfTodo(ctx, todoID)
}
