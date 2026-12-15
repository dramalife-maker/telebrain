package repository

import (
	"context"
	"fmt"
	"strings"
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

// Create implements todo.Repository: the todo and the link of its advice are one transaction.
func (repository *TodoRepository) Create(ctx context.Context, draft todo.Draft) (int64, error) {
	var id int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		id, err = insertTodo(tx, draft)
		return err
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// insertTodo inserts the todo of draft inside tx, links its advice and returns the id.
func insertTodo(tx *gorm.DB, draft todo.Draft) (int64, error) {
	status := draft.Status
	if status == "" {
		status = todo.StatusOpen
	}
	row := models.Todo{
		Title: draft.Title, Content: draft.Content, Status: status,
		DueAt: whenToModel(draft.DueAt), StartAt: whenToModel(draft.StartAt), TypeID: draft.TypeID,
		SourceType: draft.SourceType, Source: draft.Source, Params: draft.Params,
		CreatedAt: models.Time{Time: draft.At}, UpdatedAt: models.Time{Time: draft.At},
	}
	if err := tx.Create(&row).Error; err != nil {
		return 0, fmt.Errorf("insert todo: %w", translateForeignKey(err, todo.ErrTypeNotFound))
	}
	if draft.AdviceID != nil {
		linked, err := linkAdviceTodo(tx, *draft.AdviceID, row.ID, false, draft.At)
		if err != nil {
			return 0, err
		}
		if linked && draft.RecordAdviceContent {
			if err := recordAutoContent(tx, row.ID, draft.Content, draft.At); err != nil {
				return 0, err
			}
		}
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

// Update implements todo.Repository: it reads the todo and runs change inside one transaction (the connection string
// begins every transaction with the write lock) and writes only the columns of the patch change returns. A status that
// goes between closed and not closed moves the advice of the todo in the same transaction.
func (repository *TodoRepository) Update(ctx context.Context, id int64, change func(current todo.Todo) (*todo.Patch, error)) (bool, error) {
	wrote := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []todoRow
		if err := tx.Raw(todoSelect+"WHERE t.id = ?", id).Scan(&rows).Error; err != nil {
			return fmt.Errorf("read todo %d: %w", id, err)
		}
		if len(rows) == 0 {
			return todo.ErrNotFound
		}
		patch, err := change(rows[0].toDomain())
		if err != nil {
			return err
		}
		if patch == nil {
			return nil
		}
		statement, arguments := patchStatement(*patch, id)
		if err := tx.Exec(statement, arguments...).Error; err != nil {
			return fmt.Errorf("update todo %d: %w", id, translateForeignKey(err, todo.ErrTypeNotFound))
		}
		if patch.Status != nil {
			if err := followTodoStatus(tx, id, rows[0].Status, *patch.Status, patch.At); err != nil {
				return err
			}
		}
		if patch.Advice.Set {
			if err := relinkTodo(tx, id, patch.Advice.Value, patch.At); err != nil {
				return err
			}
		}
		wrote = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return wrote, nil
}

// writeContentOfRecord replaces the content of an open todo that still holds what inbox_advice_todos records for it, and
// reports whether it did. The statement starts with UPDATE todos SET, which the write observer reads the table from.
func writeContentOfRecord(tx *gorm.DB, todoID int64, content string, now time.Time) (bool, error) {
	result := tx.Exec(`UPDATE todos SET content = ?, updated_at = ? WHERE id = ? AND status NOT IN `+closedTodoStatuses+`
		AND content = (SELECT auto_content FROM inbox_advice_todos WHERE todo_id = ?)`, content, models.Time{Time: now}, todoID, todoID)
	if result.Error != nil {
		return false, fmt.Errorf("write the content of todo %d: %w", todoID, result.Error)
	}
	return result.RowsAffected == 1, nil
}

// relinkTodo links the todo to the advice, or takes it from its advice when advice is nil; todo.ErrUnknownAdvice when
// there is no such advice.
func relinkTodo(tx *gorm.DB, todoID int64, advice *int64, at time.Time) error {
	if advice == nil {
		return unlinkTodo(tx, todoID, at)
	}
	var found int64
	if err := tx.Raw(`SELECT count(*) FROM inbox_advice_batches WHERE id = ?`, *advice).Scan(&found).Error; err != nil {
		return fmt.Errorf("check advice %d: %w", *advice, err)
	}
	if found == 0 {
		return todo.ErrUnknownAdvice
	}
	_, err := linkAdviceTodo(tx, *advice, todoID, false, at)
	return err
}

// patchStatement is the UPDATE of a patch. Every fragment of the statement text is a constant of this function and the
// statement starts with UPDATE todos SET, which the write observer reads the table from; values only travel as bound
// arguments.
func patchStatement(patch todo.Patch, id int64) (string, []any) {
	at := models.Time{Time: patch.At}
	sets, arguments := []string{"updated_at = ?"}, []any{at}
	if patch.Title != nil {
		sets, arguments = append(sets, "title = ?"), append(arguments, *patch.Title)
	}
	if patch.Content != nil {
		sets, arguments = append(sets, "content = ?"), append(arguments, *patch.Content)
	}
	if patch.TypeID.Set {
		sets, arguments = append(sets, "type_id = ?"), append(arguments, patch.TypeID.Value)
	}
	if patch.StartAt.Set {
		sets, arguments = append(sets, "start_at = ?"), append(arguments, whenToModel(patch.StartAt.Value))
	}
	if patch.DueAt.Set {
		sets, arguments = append(sets, "due_at = ?"), append(arguments, whenToModel(patch.DueAt.Value))
	}
	if patch.Status != nil {
		sets, arguments = append(sets, "status = ?"), append(arguments, *patch.Status)
	}
	switch patch.Completed {
	case todo.CompletedNow:
		sets, arguments = append(sets, "completed_at = ?"), append(arguments, at)
	case todo.CompletedClear:
		sets = append(sets, "completed_at = NULL")
	case todo.CompletedKeep:
	}
	if patch.Params.Set {
		sets, arguments = append(sets, "params = ?"), append(arguments, patch.Params.Value)
	}
	return "UPDATE todos SET " + strings.Join(sets, ", ") + " WHERE id = ?", append(arguments, id)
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

// doneOrder orders done todos by completion time, newest first, those without a completion time last.
const doneOrder = ` ORDER BY t.completed_at IS NULL, t.completed_at DESC, t.id DESC LIMIT ?`

// ListByStatus lists todos with the status (any status when empty), ordered by due time then id; the done todos are
// ordered by completion time, newest first, those without one last.
func (repository *TodoRepository) ListByStatus(ctx context.Context, status string, limit int) ([]todo.Todo, error) {
	if status == "" {
		return repository.list(ctx, "all", todoSelect+todoOrder, limit)
	}
	if status == todo.StatusDone {
		return repository.list(ctx, status, todoSelect+"WHERE t.status = ?"+doneOrder, status, limit)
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

// overwriteContentAndOrigin writes content over whatever the todo holds and keeps origin in its source.
func overwriteContentAndOrigin(tx *gorm.DB, todoID int64, content, origin string, now time.Time) error {
	err := tx.Exec(`UPDATE todos SET content = ?, updated_at = ?,
		source = CASE WHEN json_valid(source) THEN json_set(source, '$.origin', ?) ELSE json_object('origin', ?) END
		WHERE id = ?`, content, models.Time{Time: now}, origin, origin, todoID).Error
	if err != nil {
		return fmt.Errorf("write the content of todo %d: %w", todoID, err)
	}
	return nil
}
