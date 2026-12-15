package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"telebrain/domain/inbox"

	"gorm.io/gorm"
)

// The record of what was last written into a todo from its advice: inbox_advice_todos.auto_content and auto_synced_at,
// both set or both NULL. A todo whose content equals the record follows the advice; one that differs was edited by the
// owner and is left alone; one without a record never followed it.

// recordAutoContent notes content as what was last written into the todo from its advice, while the todo still holds it.
func recordAutoContent(tx *gorm.DB, todoID int64, content string, now time.Time) error {
	err := tx.Exec(`UPDATE inbox_advice_todos SET auto_content = ?, auto_synced_at = ?
		WHERE todo_id = ? AND (SELECT content FROM todos WHERE id = ?) = ?`, content, stamp(now), todoID, todoID, content).Error
	if err != nil {
		return fmt.Errorf("record the content of todo %d from its advice: %w", todoID, err)
	}
	return nil
}

// followAdvice rewrites every todo of the advice that still holds what was last written from it with the content of the
// advice as it is now, under the line that tells when. It runs in the transaction that changed the advice. A todo that
// is done, cancelled, edited, without a record or without its origin is left alone, and so is one whose content would
// not change but for that line.
func followAdvice(tx *gorm.DB, adviceID int64, now time.Time) error {
	var todos []struct {
		ID          int64
		Source      *string
		AutoContent string
	}
	err := tx.Raw(`SELECT t.id, t.source, l.auto_content FROM inbox_advice_todos l JOIN todos t ON t.id = l.todo_id
		WHERE l.advice_id = ? AND t.status NOT IN `+closedTodoStatuses+` AND t.content = l.auto_content ORDER BY t.id`, adviceID).Scan(&todos).Error
	if err != nil {
		return fmt.Errorf("read the todos that follow advice %d: %w", adviceID, err)
	}
	if len(todos) == 0 {
		return nil
	}
	advice, err := adviceContentOf(tx, adviceID)
	if err != nil {
		return err
	}
	for _, followed := range todos {
		origin := originOf(followed.Source)
		content, readable := inbox.AdviceContent(advice.ResultJSON, advice.AnswersJSON, origin)
		if !readable || origin == "" || inbox.WithoutSyncStamp(content) == inbox.WithoutSyncStamp(followed.AutoContent) {
			continue
		}
		if err := rewriteFollowingTodo(tx, followed.ID, inbox.StampSynced(content, now), now); err != nil {
			return err
		}
	}
	return nil
}

// rewriteFollowingTodo writes content into the todo and its record, both only while the todo still holds the record.
func rewriteFollowingTodo(tx *gorm.DB, todoID int64, content string, now time.Time) error {
	written, err := writeContentOfRecord(tx, todoID, content, now)
	if err != nil || !written {
		return err
	}
	err = tx.Exec(`UPDATE inbox_advice_todos SET auto_content = ?, auto_synced_at = ? WHERE todo_id = ? AND auto_content IS NOT NULL`,
		content, stamp(now), todoID).Error
	if err != nil {
		return fmt.Errorf("record the content of todo %d from its advice: %w", todoID, err)
	}
	return nil
}

// adviceContent is what the content of a todo is made of, as the advice holds it.
type adviceContent struct {
	ResultJSON  *string `gorm:"column:result_json"`
	AnswersJSON *string `gorm:"column:answers_json"`
}

func adviceContentOf(tx *gorm.DB, adviceID int64) (adviceContent, error) {
	var content adviceContent
	if err := tx.Raw(`SELECT result_json, answers_json FROM inbox_advice_batches WHERE id = ?`, adviceID).Scan(&content).Error; err != nil {
		return adviceContent{}, fmt.Errorf("read the content of advice %d: %w", adviceID, err)
	}
	return content, nil
}

// originOf is the origin kept in the source of a todo; "" without one.
func originOf(source *string) string {
	var detail struct{ Origin string }
	if source != nil {
		// a source that is not an object has no origin
		_ = json.Unmarshal([]byte(*source), &detail)
	}
	return detail.Origin
}

var _ inbox.AdviceSync = (*InboxAdviceRepository)(nil)

// syncLink is the link of a todo to its advice as the sync reads it.
type syncLink struct {
	AdviceID    int64
	AutoContent *string
	Content     *string
	Source      *string
	Closed      bool
}

// linkOfTodo reads the link of the todo; found is false for a todo without advice.
func linkOfTodo(tx *gorm.DB, todoID int64) (link syncLink, found bool, err error) {
	var links []syncLink
	err = tx.Raw(`SELECT l.advice_id, l.auto_content, t.content, t.source, t.status IN `+closedTodoStatuses+` AS closed
		FROM inbox_advice_todos l JOIN todos t ON t.id = l.todo_id WHERE l.todo_id = ?`, todoID).Scan(&links).Error
	if err != nil {
		return syncLink{}, false, fmt.Errorf("read the advice of todo %d: %w", todoID, err)
	}
	if len(links) == 0 {
		return syncLink{}, false, nil
	}
	return links[0], true, nil
}

// SyncOfTodo implements inbox.AdviceSync.
func (repository *InboxAdviceRepository) SyncOfTodo(ctx context.Context, todoID int64) (inbox.TodoSync, bool, error) {
	link, found, err := linkOfTodo(repository.db.WithContext(ctx), todoID)
	if err != nil || !found {
		return inbox.TodoSync{}, false, err
	}
	sync := inbox.TodoSync{State: inbox.AdviceSyncNone, Closed: link.Closed, Origin: originOf(link.Source)}
	if link.AutoContent != nil {
		sync.State = inbox.AdviceSyncStopped
		if link.Content != nil && *link.Content == *link.AutoContent {
			sync.State = inbox.AdviceSyncing
		}
	}
	if sync.Origin != "" {
		return sync, true, nil
	}
	if sync.Message = messageOf(link.Source); sync.Message == nil {
		latest, owned, err := repository.LatestOwnedInbound(ctx, link.AdviceID)
		if err != nil {
			return inbox.TodoSync{}, false, err
		}
		if owned {
			sync.Message = &latest
		}
	}
	return sync, true, nil
}

// messageOf is the message the source of a todo names; nil when it names none.
func messageOf(source *string) *inbox.SourceRef {
	var detail struct {
		ChatID    int64   `json:"chat_id"`
		ThreadID  *string `json:"thread_id"`
		MessageID int64   `json:"message_id"`
	}
	if source != nil {
		// a source of another shape names no message
		_ = json.Unmarshal([]byte(*source), &detail)
	}
	if detail.MessageID == 0 {
		return nil
	}
	message := &inbox.SourceRef{ChatID: detail.ChatID, MessageID: detail.MessageID}
	if detail.ThreadID != nil {
		message.ThreadKey = *detail.ThreadID
	}
	return message
}

// ResumeSync implements inbox.AdviceSync.
func (repository *InboxAdviceRepository) ResumeSync(ctx context.Context, todoID int64, origin string, now time.Time) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		link, found, err := linkOfTodo(tx, todoID)
		switch {
		case err != nil:
			return err
		case !found:
			return inbox.ErrTodoWithoutAdvice
		case link.Closed:
			return inbox.ErrTodoClosed
		}
		advice, err := adviceContentOf(tx, link.AdviceID)
		if err != nil {
			return err
		}
		content, readable := inbox.AdviceContent(advice.ResultJSON, advice.AnswersJSON, origin)
		if !readable {
			return inbox.ErrAdviceUnreadable
		}
		content = inbox.StampSynced(content, now)
		if err := overwriteContentAndOrigin(tx, todoID, content, origin, now); err != nil {
			return err
		}
		err = tx.Exec(`UPDATE inbox_advice_todos SET auto_content = ?, auto_synced_at = ? WHERE todo_id = ?`, content, stamp(now), todoID).Error
		if err != nil {
			return fmt.Errorf("record the content of todo %d from its advice: %w", todoID, err)
		}
		return nil
	})
}
