package repository

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"telebrain/domain/studio"

	"gorm.io/gorm"
)

// Handover implements studio.Repository.
func (repository *StudioRepository) Handover(ctx context.Context, draft studio.HandoverDraft, now time.Time) (studio.Handover, error) {
	text, err := studio.CleanHandoverText(draft.Text)
	if err != nil {
		return studio.Handover{}, err
	}
	if len(draft.Owner) < studio.MinHandoverOwner || len(draft.Owner) > studio.MaxHandoverOwner {
		return studio.Handover{}, studio.ErrHandoverOwner
	}
	if text == "" {
		text = studio.EmptyHandover
	}
	var handover studio.Handover
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if exists, err := count(tx, `SELECT count(*) FROM studios WHERE id = ?`, draft.StudioID); err != nil || exists == 0 {
			if err != nil {
				return err
			}
			return studio.ErrNotFound
		}
		quoted := make([]int64, 0, len(draft.Owner))
		for _, owner := range draft.Owner {
			copied, err := copyOwner(tx, draft.StudioID, owner, now)
			if err != nil {
				return err
			}
			handover.Copies = append(handover.Copies, copied)
			quoted = append(quoted, copied.ID)
		}
		handover.Message = studio.Message{StudioID: draft.StudioID, Role: studio.MessageCoordinator, Body: text, TaskIDs: []int64{}, Quoted: quoted, SaidAt: now, CreatedAt: now}
		if handover.Message.ID, err = insertMessage(tx, handover.Message); err != nil {
			return err
		}
		handover.Item = studio.PMItem{
			StudioID: draft.StudioID, Body: studio.HandoverPrompt(handover.Message, handover.Copies), SourceMessageID: handover.Message.ID, Handover: true, CreatedAt: now,
		}
		handover.Item.ID, err = queuePM(tx, handover.Item)
		return err
	})
	if err != nil {
		return studio.Handover{}, err
	}
	return handover, nil
}

// copyOwner is the owner message of a studio copied from a main-conversation message, storing it the first time.
func copyOwner(tx *gorm.DB, studioID int64, owner studio.HomeWords, now time.Time) (studio.Message, error) {
	var rows []studioMessageRow
	if err := tx.Raw(`SELECT `+messageColumns+` FROM studio_messages WHERE studio_id = ? AND home_message_id = ?`, studioID, owner.HomeMessageID).Scan(&rows).Error; err != nil {
		return studio.Message{}, fmt.Errorf("read a copied owner message: %w", err)
	}
	if len(rows) > 0 {
		return rows[0].message(), nil
	}
	body := owner.Text
	if length := utf8.RuneCountInString(body); length < 1 || length > studio.MaxCopiedChars {
		return studio.Message{}, studio.ErrMessage
	}
	homeID := owner.HomeMessageID
	copied := studio.Message{StudioID: studioID, Role: studio.MessageOwner, Body: body, TaskIDs: []int64{}, HomeMessageID: &homeID, Quoted: []int64{}, SaidAt: owner.SaidAt, CreatedAt: now}
	id, err := insertMessage(tx, copied)
	if err != nil {
		return studio.Message{}, err
	}
	copied.ID = id
	return copied, nil
}

// CoordinatorTasks implements studio.Repository.
func (repository *StudioRepository) CoordinatorTasks(ctx context.Context, studioID int64, endedSince time.Time, limit int) ([]studio.Task, error) {
	return repository.tasks(ctx, `SELECT `+taskColumns+` FROM studio_tasks
		WHERE (? = 0 OR studio_id = ?) AND (ended_at IS NULL OR ended_at >= ? OR `+reviewing+`)
		ORDER BY CASE WHEN status = 'needs_you' THEN 0 WHEN `+reviewing+` THEN 1 WHEN status = 'running' THEN 2 WHEN status = 'queued' THEN 3 ELSE 4 END,
			CASE WHEN ended_at IS NULL THEN id END, ended_at DESC, id DESC
		LIMIT ?`, studioID, studioID, stamp(endedSince), limit)
}

// TaskCounts implements studio.Repository.
func (repository *StudioRepository) TaskCounts(ctx context.Context) (map[int64]map[studio.TaskStatus]int, error) {
	var rows []struct {
		StudioID int64
		Status   string
		Count    int
	}
	if err := repository.db.WithContext(ctx).Raw(`SELECT studio_id, CASE WHEN ` + reviewing + ` THEN 'review' ELSE status END AS status, count(*) AS count
		FROM studio_tasks WHERE status IN ('queued','running','needs_you') OR ` + reviewing + ` GROUP BY 1, 2`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count the open studio tasks: %w", err)
	}
	counts := map[int64]map[studio.TaskStatus]int{}
	for _, row := range rows {
		if counts[row.StudioID] == nil {
			counts[row.StudioID] = map[studio.TaskStatus]int{}
		}
		counts[row.StudioID][studio.TaskStatus(row.Status)] = row.Count
	}
	return counts, nil
}
