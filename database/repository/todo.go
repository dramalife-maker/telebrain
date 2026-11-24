package repository

import (
	"context"
	"fmt"
	"time"

	"telebrain/database/models"
	"telebrain/domain/todo"

	"gorm.io/gorm"
)

const todoSelect = `SELECT t.id, t.title, t.content, t.status, t.due_at, t.start_at,
	t.type_id, y.name AS type_name, t.completed_at, t.source_type, t.source, t.params
	FROM todos t LEFT JOIN todo_types y ON y.id = t.type_id `

const todoOrder = ` ORDER BY t.due_at IS NULL, t.due_at, t.id LIMIT ?`

// todoRow is a todos row joined with its type name.
type todoRow struct {
	ID          int64
	Title       string
	Content     string
	Status      string
	DueAt       *models.When
	StartAt     *models.When
	TypeID      *int64
	TypeName    *string
	CompletedAt *models.Time
	SourceType  *string
	Source      *string
	Params      *string
}

func (row todoRow) toDomain() todo.Todo {
	return todo.Todo{
		ID: row.ID, Title: row.Title, Content: row.Content, Status: row.Status,
		DueAt: whenToDomain(row.DueAt), StartAt: whenToDomain(row.StartAt), TypeID: row.TypeID, TypeName: row.TypeName,
		CompletedAt: timeToDomain(row.CompletedAt), SourceType: row.SourceType, Source: row.Source, Params: row.Params,
	}
}

func whenToDomain(stored *models.When) *todo.When {
	if stored == nil || stored.Time.IsZero() {
		return nil
	}
	when := todo.NewWhen(stored.Time, stored.HasClock)
	return &when
}

func whenToModel(when *todo.When) *models.When {
	if when == nil {
		return nil
	}
	return &models.When{Time: when.Time(), HasClock: when.HasClock()}
}

func timeToDomain(stored *models.Time) *time.Time {
	if stored == nil || stored.IsZero() {
		return nil
	}
	instant := stored.Time
	return &instant
}

// TodoRepository stores todos in the todos table.
type TodoRepository struct {
	db *gorm.DB
}

var _ todo.Repository = (*TodoRepository)(nil)

// NewTodoRepository creates the repository on db.
func NewTodoRepository(db *gorm.DB) *TodoRepository {
	return &TodoRepository{db: db}
}

// Create inserts a todo and returns its id.
func (repository *TodoRepository) Create(ctx context.Context, draft todo.Draft) (int64, error) {
	row := models.Todo{
		Title: draft.Title, Content: draft.Content, Status: todo.StatusOpen,
		DueAt: whenToModel(draft.DueAt), StartAt: whenToModel(draft.StartAt), TypeID: draft.TypeID,
		SourceType: draft.SourceType, Source: draft.Source, Params: draft.Params,
		CreatedAt: models.Time{Time: draft.At}, UpdatedAt: models.Time{Time: draft.At},
	}
	if err := repository.db.WithContext(ctx).Create(&row).Error; err != nil {
		return 0, fmt.Errorf("insert todo: %w", translateForeignKey(err, todo.ErrTypeNotFound))
	}
	return row.ID, nil
}

// Get returns the todo, or todo.ErrNotFound.
func (repository *TodoRepository) Get(ctx context.Context, id int64) (todo.Todo, error) {
	var rows []todoRow
	if err := repository.db.WithContext(ctx).Raw(todoSelect+"WHERE t.id = ?", id).Scan(&rows).Error; err != nil {
		return todo.Todo{}, fmt.Errorf("read todo %d: %w", id, err)
	}
	if len(rows) == 0 {
		return todo.Todo{}, todo.ErrNotFound
	}
	return rows[0].toDomain(), nil
}

// Replace rewrites a todo, or returns todo.ErrNotFound.
func (repository *TodoRepository) Replace(ctx context.Context, id int64, replacement todo.Replacement) error {
	statement := `UPDATE todos SET title = ?, content = ?, type_id = ?, start_at = ?, due_at = ?, status = ?,
		completed_at = CASE ? WHEN 'keep' THEN completed_at WHEN 'now' THEN ? ELSE NULL END, updated_at = ?`
	at := models.Time{Time: replacement.At}
	arguments := []any{replacement.Title, replacement.Content, replacement.TypeID, whenToModel(replacement.StartAt), whenToModel(replacement.DueAt),
		replacement.Status, completedModeName(replacement.CompletedMode), at, at}
	if replacement.ReplaceParams {
		statement += ", params = ?"
		arguments = append(arguments, replacement.Params)
	}
	statement += " WHERE id = ?"
	arguments = append(arguments, id)

	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	if result.Error != nil {
		return fmt.Errorf("update todo %d: %w", id, translateForeignKey(result.Error, todo.ErrTypeNotFound))
	}
	if result.RowsAffected == 0 {
		return todo.ErrNotFound
	}
	return nil
}

func completedModeName(mode todo.CompletedMode) string {
	switch mode {
	case todo.CompletedKeep:
		return "keep"
	case todo.CompletedNow:
		return "now"
	default:
		return "clear"
	}
}

func (repository *TodoRepository) list(ctx context.Context, description, query string, arguments ...any) ([]todo.Todo, error) {
	var rows []todoRow
	if err := repository.db.WithContext(ctx).Raw(query, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list %s todos: %w", description, err)
	}
	todos := make([]todo.Todo, 0, len(rows))
	for _, row := range rows {
		todos = append(todos, row.toDomain())
	}
	return todos, nil
}

// ListByStatus lists todos with the status (any status when empty), ordered by due time then id.
func (repository *TodoRepository) ListByStatus(ctx context.Context, status string, limit int) ([]todo.Todo, error) {
	if status == "" {
		return repository.list(ctx, "all", todoSelect+todoOrder, limit)
	}
	return repository.list(ctx, status, todoSelect+"WHERE t.status = ?"+todoOrder, status, limit)
}

// ListActive lists open and doing todos, ordered by due time then id.
func (repository *TodoRepository) ListActive(ctx context.Context, limit int) ([]todo.Todo, error) {
	return repository.list(ctx, "active", todoSelect+"WHERE t.status IN ('open', 'doing')"+todoOrder, limit)
}

// completedSelect lists the done todos with a completion time, newest first; it is the query of idx_todos_completed.
const completedSelect = todoSelect + `WHERE t.status = 'done' AND t.completed_at IS NOT NULL ORDER BY t.completed_at DESC, t.id DESC LIMIT ?`

// ListDoneWithCompletedAt lists at most limit done todos that have a completion time, newest first.
func (repository *TodoRepository) ListDoneWithCompletedAt(ctx context.Context, limit int) ([]todo.Todo, error) {
	return repository.list(ctx, "completed", completedSelect, limit)
}

// ListDoneDueBetween lists the done todos whose due day (YYYY-MM-DD) is from through to, by due time then id.
func (repository *TodoRepository) ListDoneDueBetween(ctx context.Context, from, to string) ([]todo.Todo, error) {
	return repository.list(ctx, "done in range", todoSelect+"WHERE t.status = 'done' AND t.due_at IS NOT NULL AND substr(t.due_at, 1, 10) >= ? AND substr(t.due_at, 1, 10) <= ? ORDER BY t.due_at, t.id", from, to)
}

// SetStatus changes the status and start time; it reports false when the todo is missing or already has the status.
func (repository *TodoRepository) SetStatus(ctx context.Context, id int64, status string, startAt *todo.When, at time.Time) (bool, error) {
	stamp := models.Time{Time: at}
	result := repository.db.WithContext(ctx).Exec(`UPDATE todos SET status = ?, start_at = ?,
		completed_at = CASE WHEN ? = 'done' THEN ? ELSE NULL END, updated_at = ?
		WHERE id = ? AND status != ?`, status, whenToModel(startAt), status, stamp, stamp, id, status)
	if result.Error != nil {
		return false, fmt.Errorf("set todo %d status: %w", id, result.Error)
	}
	return result.RowsAffected > 0, nil
}

func (repository *TodoRepository) exists(ctx context.Context, table string, id int64) (bool, error) {
	var count int64
	if err := repository.db.WithContext(ctx).Table(table).Where("id = ?", id).Count(&count).Error; err != nil {
		return false, fmt.Errorf("check %s %d: %w", table, id, err)
	}
	return count > 0, nil
}

// Exists reports whether the todo exists.
func (repository *TodoRepository) Exists(ctx context.Context, id int64) (bool, error) {
	return repository.exists(ctx, "todos", id)
}

// TypeExists reports whether the todo type exists.
func (repository *TodoRepository) TypeExists(ctx context.Context, typeID int64) (bool, error) {
	return repository.exists(ctx, "todo_types", typeID)
}

// AdviceExists reports whether the inbox advice exists.
func (repository *TodoRepository) AdviceExists(ctx context.Context, adviceID int64) (bool, error) {
	return repository.exists(ctx, "inbox_advice_batches", adviceID)
}
