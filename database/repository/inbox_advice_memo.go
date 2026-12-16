package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/inbox"
	"telebrain/domain/memory"

	"gorm.io/gorm"
)

var _ inbox.MemoStore = (*InboxAdviceRepository)(nil)

// SaveMemo implements inbox.MemoStore.
func (repository *InboxAdviceRepository) SaveMemo(ctx context.Context, adviceID int64, save inbox.MemoSave, now time.Time) (inbox.SavedMemo, error) {
	var saved inbox.SavedMemo
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		batch, err := adviceIn(tx, adviceID)
		if err != nil {
			return err
		}
		if !batch.Open() {
			return inbox.ErrAdviceInvalidState
		}
		if save.ReplaceID == nil {
			saved.MemoryID, err = addGlobalMemory(tx, save.Memo, adviceID, now)
		} else {
			saved.MemoryID = *save.ReplaceID
			saved.Scope, err = replaceMemory(tx, *save.ReplaceID, save.Memo, adviceID, now)
		}
		if err != nil {
			return err
		}
		if err := recordDecision(tx, adviceID, inbox.DecisionMemo, map[string]int64{"memory_id": saved.MemoryID}, now); err != nil {
			return err
		}
		if !isInformational(batch.ResultJSON) {
			return nil
		}
		at := stamp(now)
		saved.Dismissed = true
		return tx.Exec(`UPDATE inbox_advice_batches SET dismissed_at = ?, track_next_remind_at = NULL, updated_at = ? WHERE id = ? AND `+openPredicate, at, at, adviceID).Error
	})
	if err != nil {
		return inbox.SavedMemo{}, err
	}
	return saved, nil
}

// adviceIn reads an advice inside tx; inbox.ErrAdviceNotFound when there is none.
func adviceIn(tx *gorm.DB, id int64) (inbox.AdviceBatch, error) {
	var row models.InboxAdviceBatch
	err := tx.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return inbox.AdviceBatch{}, inbox.ErrAdviceNotFound
	}
	if err != nil {
		return inbox.AdviceBatch{}, fmt.Errorf("read advice: %w", err)
	}
	return adviceOf(row), nil
}

func isInformational(resultJSON *string) bool {
	var result inbox.AdviceAnalysisResult
	return resultJSON != nil && json.Unmarshal([]byte(*resultJSON), &result) == nil && result.Kind == inbox.KindFYI
}

// addGlobalMemory inserts the memo as a global memory unless the global scope is full.
func addGlobalMemory(tx *gorm.DB, memo inbox.AdviceMemo, adviceID int64, now time.Time) (int64, error) {
	var count int64
	if err := tx.Raw("SELECT COUNT(*) FROM memories WHERE chat_id IS NULL").Scan(&count).Error; err != nil {
		return 0, fmt.Errorf("count memories: %w", err)
	}
	if count >= memory.MaxCount {
		return 0, memory.ErrAtLimit
	}
	return insertMemory(tx, memory.Memory{
		Content: memo.Content, Title: memo.Title, Tag: memo.Tag, ExpiresAt: memo.ExpiresAt, SourceAdviceID: &adviceID,
	}, now)
}

// replaceMemory writes the memo over the memory of id, of whatever scope, and returns that scope; memory.ErrHabit for
// a habit.
func replaceMemory(tx *gorm.DB, id int64, memo inbox.AdviceMemo, adviceID int64, now time.Time) (memory.Scope, error) {
	var tags []string
	if err := tx.Raw("SELECT ifnull(tag, '') FROM memories WHERE id = ?", id).Scan(&tags).Error; err != nil {
		return memory.Scope{}, fmt.Errorf("read the memory to replace: %w", err)
	}
	if len(tags) > 0 && tags[0] == memory.TagHabit {
		return memory.Scope{}, memory.ErrHabit
	}
	result := tx.Exec("UPDATE memories SET content = ?, title = ?, tag = ?, expires_at = ?, source_advice_id = ?, updated_at = ? WHERE id = ?",
		memo.Content, nullIfEmpty(memo.Title), nullIfEmpty(memo.Tag), nullIfEmpty(memo.ExpiresAt), adviceID, models.Time{Time: now}, id)
	if result.Error != nil {
		return memory.Scope{}, fmt.Errorf("replace memory: %w", result.Error)
	}
	if result.RowsAffected == 0 {
		return memory.Scope{}, memory.ErrNotFound
	}
	var rows []memoryRow
	if err := tx.Raw(memoryColumns+"WHERE id = ?", id).Scan(&rows).Error; err != nil || len(rows) == 0 {
		return memory.Scope{}, fmt.Errorf("read the replaced memory: %w", err)
	}
	return rows[0].toMemory().Scope, nil
}
