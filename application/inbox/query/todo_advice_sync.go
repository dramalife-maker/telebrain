package query

import (
	"context"

	"telebrain/domain/inbox"
)

// TodoAdviceSync reads how the content of a todo stands to its advice.
type TodoAdviceSync struct {
	sync inbox.AdviceSync
}

// NewTodoAdviceSync creates the query.
func NewTodoAdviceSync(sync inbox.AdviceSync) *TodoAdviceSync {
	return &TodoAdviceSync{sync: sync}
}

// State returns "" for a todo without advice.
func (query *TodoAdviceSync) State(ctx context.Context, todoID int64) (inbox.AdviceSyncState, error) {
	sync, found, err := query.sync.SyncOfTodo(ctx, todoID)
	if err != nil || !found {
		return "", err
	}
	return sync.State, nil
}
