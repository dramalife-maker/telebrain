package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/heartbeat"
	"telebrain/domain/schedule"

	"pkg/taipei"

	"gorm.io/gorm"
)

// heartbeatReadLimit bounds the todos and Advice one tick reads.
const heartbeatReadLimit = 500

// HeartbeatSource reads what the heartbeat preset checks look at.
type HeartbeatSource struct {
	db        *gorm.DB
	schedules schedule.Repository
}

var _ heartbeat.Source = (*HeartbeatSource)(nil)

// NewHeartbeatSource creates the source on db; schedules lists the schedules of the preview.
func NewHeartbeatSource(db *gorm.DB, schedules schedule.Repository) *HeartbeatSource {
	return &HeartbeatSource{db: db, schedules: schedules}
}

type heartbeatTodoRow struct {
	ID        int64
	Title     string
	Content   string
	Status    string
	DueAt     *models.When
	UpdatedAt models.Time
}

type heartbeatCandidateRow struct {
	ChatTitle   *string
	ThreadTitle *string
	Count       int
}

type heartbeatFollowupRow struct {
	ID           int64
	Title        string
	AttemptCount int
}

type heartbeatAdviceRow struct {
	ID              int64
	SourceChatTitle *string
	Kind            *string
	HasTodo         bool
	SentAt          models.Time
}

// Snapshot implements heartbeat.Source.
func (source *HeartbeatSource) Snapshot(ctx context.Context, now time.Time) (heartbeat.Snapshot, error) {
	var snapshot heartbeat.Snapshot
	var todos []heartbeatTodoRow
	// due_at is read as stored: two forms, a date of 10 characters or a time with an offset; the rows are not compared in SQL.
	err := source.db.WithContext(ctx).Raw(`SELECT id, title, content, status, due_at, updated_at FROM todos
		WHERE status IN ('open', 'doing') ORDER BY due_at IS NULL, due_at, id LIMIT ?`, heartbeatReadLimit).Scan(&todos).Error
	if err != nil {
		return snapshot, fmt.Errorf("read todos of the heartbeat: %w", err)
	}
	for _, row := range todos {
		snapshot.Todos = append(snapshot.Todos, row.item())
	}

	var advice []heartbeatAdviceRow
	err = source.db.WithContext(ctx).Raw(`SELECT id, source_chat_title,
		json_extract(result_json, '$.kind') AS kind,
		EXISTS (SELECT 1 FROM inbox_advice_todos WHERE advice_id = inbox_advice_batches.id) AS has_todo, sent_at
		FROM inbox_advice_batches WHERE `+openPredicate+` AND sent_at IS NOT NULL ORDER BY sent_at, id LIMIT ?`, heartbeatReadLimit).Scan(&advice).Error
	if err != nil {
		return snapshot, fmt.Errorf("read Advice of the heartbeat: %w", err)
	}
	for _, row := range advice {
		item := heartbeat.AdviceItem{ID: row.ID, HasTodo: row.HasTodo, SentAt: row.SentAt.Time}
		if row.SourceChatTitle != nil {
			item.ChatTitle = *row.SourceChatTitle
		}
		if row.Kind != nil {
			item.Kind = *row.Kind
		}
		snapshot.Advice = append(snapshot.Advice, item)
	}

	if snapshot.Candidates, err = source.pendingCandidates(ctx); err != nil {
		return snapshot, err
	}
	if snapshot.Followups, err = source.activeFollowups(ctx); err != nil {
		return snapshot, err
	}
	snapshot.Schedules, err = source.todaysSchedules(ctx, now)
	return snapshot, err
}

// pendingCandidates counts the inbox candidates still pending, per chat and topic, the oldest waiting group first.
func (source *HeartbeatSource) pendingCandidates(ctx context.Context) ([]heartbeat.CandidateGroup, error) {
	var rows []heartbeatCandidateRow
	err := source.db.WithContext(ctx).Raw(`SELECT max(chat_title) AS chat_title, max(thread_title) AS thread_title, count(*) AS count
		FROM inbox_candidates WHERE status = 'pending' GROUP BY chat_id, thread_key ORDER BY min(created_at), chat_id, thread_key LIMIT ?`,
		heartbeatReadLimit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read inbox candidates of the heartbeat: %w", err)
	}
	groups := make([]heartbeat.CandidateGroup, 0, len(rows))
	for _, row := range rows {
		var names []string
		for _, name := range []*string{row.ChatTitle, row.ThreadTitle} {
			if name != nil && *name != "" {
				names = append(names, *name)
			}
		}
		groups = append(groups, heartbeat.CandidateGroup{Source: strings.Join(names, " › "), Count: row.Count})
	}
	return groups, nil
}

// activeFollowups are the active followups, oldest first.
func (source *HeartbeatSource) activeFollowups(ctx context.Context) ([]heartbeat.FollowupItem, error) {
	var rows []heartbeatFollowupRow
	err := source.db.WithContext(ctx).Raw(`SELECT id, title, attempt_count FROM followups WHERE status = 'active' ORDER BY id LIMIT ?`,
		heartbeatReadLimit).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read followups of the heartbeat: %w", err)
	}
	items := make([]heartbeat.FollowupItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, heartbeat.FollowupItem{ID: row.ID, Title: row.Title, Attempts: row.AttemptCount})
	}
	return items, nil
}

func (row heartbeatTodoRow) item() heartbeat.TodoItem {
	title := row.Title
	if title == "" {
		title = row.Content
	}
	item := heartbeat.TodoItem{ID: row.ID, Title: title, Status: row.Status, UpdatedAt: row.UpdatedAt.Time}
	if row.DueAt != nil && !row.DueAt.Time.IsZero() {
		item.DueDate = row.DueAt.Time.In(taipei.Location).Format(schedule.DateLayout)
		if row.DueAt.HasClock {
			due := row.DueAt.Time
			item.DueAt = &due
		}
	}
	return item
}

// todaysSchedules are the runs of the active, unpaused schedules on the Taiwan day of now; a schedule whose rule cannot
// be read is left out.
func (source *HeartbeatSource) todaysSchedules(ctx context.Context, now time.Time) ([]heartbeat.AgendaItem, error) {
	rows, err := source.schedules.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("read schedules of the heartbeat: %w", err)
	}
	dayStart := startOfDay(now)
	today := dayStart.Format(schedule.DateLayout)
	var items []heartbeat.AgendaItem
	for _, row := range rows {
		if row.Status != schedule.StatusActive || row.IsPaused() {
			continue
		}
		occurrences, err := schedule.ExpandOccurrences(row.IsRecurring, row.Cron, today, today, dayStart)
		var bad schedule.BadSchedule
		if errors.As(err, &bad) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, occurrence := range occurrences {
			items = append(items, heartbeat.AgendaItem{Time: occurrence.Time, Title: row.Title})
		}
	}
	return items, nil
}
