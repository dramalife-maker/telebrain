package repository

import (
	"context"
	"fmt"

	"telebrain/domain/inbox"
)

var _ inbox.TodoFinder = (*TodoRepository)(nil)

// FindInboxTodo implements inbox.TodoFinder: the oldest todo that was made from the inbox message. The source is read as
// JSON, so the order of its keys, which the Rust implementation did not keep fixed, does not matter; a source that is
// not JSON never matches.
func (repository *TodoRepository) FindInboxTodo(ctx context.Context, chatID int64, threadID *string, messageID int64) (int64, bool, error) {
	var ids []int64
	err := repository.db.WithContext(ctx).Raw(
		`SELECT id FROM todos
		 WHERE source_type = 'inbox_candidate'
		   AND CASE WHEN json_valid(source)
		            THEN json_extract(source, '$.chat_id') = ? AND json_extract(source, '$.message_id') = ? AND json_extract(source, '$.thread_id') IS ?
		            ELSE 0 END
		 ORDER BY id LIMIT 1`, chatID, messageID, threadID).Scan(&ids).Error
	if err != nil {
		return 0, false, fmt.Errorf("look for the todo of an inbox message: %w", err)
	}
	if len(ids) == 0 {
		return 0, false, nil
	}
	return ids[0], true, nil
}
