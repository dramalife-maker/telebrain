package command

import (
	"context"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"
)

// MemoryNotice tells the live main-chat sessions about a memory that was added or updated.
type MemoryNotice interface {
	Added(ctx context.Context, content string, scope memory.Scope)
	Updated(ctx context.Context, content string, scope memory.Scope)
}

// SaveMemoInput is the memo the operator confirmed for an advice.
type SaveMemoInput struct {
	AdviceID  int64
	Memo      inbox.AdviceMemo
	ReplaceID *int64
}

// SaveAdviceMemo keeps the memo of an advice as a long-term memory.
type SaveAdviceMemo struct {
	store     inbox.MemoStore
	publisher event.Publisher
	notices   MemoryNotice
	now       func() time.Time
}

// NewSaveAdviceMemo creates the command; now is time.Now in production.
func NewSaveAdviceMemo(store inbox.MemoStore, publisher event.Publisher, notices MemoryNotice, now func() time.Time) *SaveAdviceMemo {
	return &SaveAdviceMemo{store: store, publisher: publisher, notices: notices, now: now}
}

// Handle validates the memo by the long-term memory rules and saves it; the errors are those of the rules and of
// inbox.MemoStore, and memory.ErrHabit for a memo tagged memory.TagHabit. Publishing and telling the sessions follow the write.
func (command *SaveAdviceMemo) Handle(ctx context.Context, input SaveMemoInput) (inbox.SavedMemo, error) {
	cleaned, err := memory.Changes{
		Content: &input.Memo.Content, Title: &input.Memo.Title, Tag: &input.Memo.Tag, ExpiresAt: &input.Memo.ExpiresAt,
	}.Clean()
	if err != nil {
		return inbox.SavedMemo{}, err
	}
	if *cleaned.Tag == memory.TagHabit {
		return inbox.SavedMemo{}, memory.ErrHabit
	}
	memo := inbox.AdviceMemo{Title: *cleaned.Title, Content: *cleaned.Content, Tag: *cleaned.Tag, ExpiresAt: *cleaned.ExpiresAt}
	saved, err := command.store.SaveMemo(ctx, input.AdviceID, inbox.MemoSave{Memo: memo, ReplaceID: input.ReplaceID}, command.now())
	if err != nil {
		return inbox.SavedMemo{}, err
	}
	command.publisher.Publish(event.TopicMemory)
	if input.ReplaceID == nil {
		command.notices.Added(ctx, memo.Content, saved.Scope)
	} else {
		command.notices.Updated(ctx, memo.Content, saved.Scope)
	}
	return saved, nil
}
