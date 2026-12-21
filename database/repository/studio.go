package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/studio"

	"gorm.io/gorm"
)

// StudioRepository stores the studios, studio_sessions, studio_tasks, studio_events, studio_messages and studio_logs
// tables. A condition on a partial index of those
// tables is a literal in the statement, so the index is used.
type StudioRepository struct {
	db *gorm.DB
}

var _ studio.Repository = (*StudioRepository)(nil)

// NewStudioRepository creates the repository on db.
func NewStudioRepository(db *gorm.DB) *StudioRepository {
	return &StudioRepository{db: db}
}

type studioRow struct {
	ID           int64
	Name         string
	Purpose      string
	ProviderID   *int64
	WindowModel  string
	WindowEffort string
	Status       string
	CreatedAt    models.Time
	UpdatedAt    models.Time
}

func (row studioRow) studio() studio.Studio {
	return studio.Studio{
		ID: row.ID, Name: row.Name, Purpose: row.Purpose, ProviderID: row.ProviderID, WindowModel: row.WindowModel, WindowEffort: row.WindowEffort,
		Status: studio.Status(row.Status), CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
}

type studioSessionRow struct {
	ID           int64
	StudioID     int64
	Role         string
	ParentID     *int64
	TaskID       *int64
	Task         string
	TaskText     string
	Model        string
	Effort       string
	ACPSessionID *string `gorm:"column:acp_session_id"`
	Status       string
	StartedAt    models.Time
	EndedAt      *models.Time
	LastEventAt  models.Time
}

func (row studioSessionRow) session() studio.Session {
	session := studio.Session{
		ID: row.ID, StudioID: row.StudioID, Role: studio.Role(row.Role), ParentID: row.ParentID, TaskID: row.TaskID, Task: row.Task, TaskText: row.TaskText,
		Model: row.Model, Effort: row.Effort, ACPSessionID: row.ACPSessionID, Status: studio.SessionStatus(row.Status),
		StartedAt: row.StartedAt.Time, LastEventAt: row.LastEventAt.Time,
	}
	if row.EndedAt != nil {
		session.EndedAt = &row.EndedAt.Time
	}
	return session
}

type studioEventRow struct {
	ID            int64
	StudioID      int64
	SessionID     *int64
	TaskID        *int64
	Kind          string
	Summary       string
	ReportJSON    *string `gorm:"column:report_json"`
	DetailJSON    *string `gorm:"column:detail_json"`
	NeedsDecision bool
	ReadAt        *models.Time
	Notify        bool
	DeliveredAt   *models.Time
	CreatedAt     models.Time
}

func (row studioEventRow) event() studio.Event {
	event := studio.Event{
		ID: row.ID, StudioID: row.StudioID, TaskID: row.TaskID, Kind: studio.EventKind(row.Kind), Summary: row.Summary,
		ReportJSON: row.ReportJSON, DetailJSON: row.DetailJSON, NeedsDecision: row.NeedsDecision, Notify: row.Notify, CreatedAt: row.CreatedAt.Time,
	}
	if row.SessionID != nil {
		event.SessionID = *row.SessionID
	}
	if row.ReadAt != nil {
		event.ReadAt = &row.ReadAt.Time
	}
	if row.DeliveredAt != nil {
		event.DeliveredAt = &row.DeliveredAt.Time
	}
	return event
}

const (
	studioColumns  = `id, name, purpose, provider_id, window_model, window_effort, status, created_at, updated_at`
	sessionColumns = `id, studio_id, role, parent_id, task_id, task, task_text, model, effort, acp_session_id, status, started_at, ended_at, last_event_at`
	eventColumns   = `id, studio_id, session_id, task_id, kind, summary, report_json, detail_json, needs_decision, read_at, notify, delivered_at, created_at`
)

// lastInsertID is the id of the row the transaction inserted last.
func lastInsertID(tx *gorm.DB) (int64, error) {
	var id int64
	if err := tx.Raw(`SELECT last_insert_rowid()`).Scan(&id).Error; err != nil {
		return 0, fmt.Errorf("read the new id: %w", err)
	}
	return id, nil
}

func isUniqueViolation(err error) bool {
	return err != nil && strings.Contains(err.Error(), uniqueViolationText)
}

// CreateStudio implements studio.Repository. SQLite folds only ASCII letters in the name index, so the names are also
// compared here with Unicode case folding, in the write that inserts.
func (repository *StudioRepository) CreateStudio(ctx context.Context, draft studio.Draft, now time.Time) (studio.Studio, error) {
	cleaned, err := draft.Clean()
	if err != nil {
		return studio.Studio{}, err
	}
	var created studio.Studio
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var names []string
		if err := tx.Raw(`SELECT name FROM studios`).Scan(&names).Error; err != nil {
			return fmt.Errorf("read the studio names: %w", err)
		}
		for _, name := range names {
			if strings.EqualFold(name, cleaned.Name) {
				return studio.ErrNameTaken
			}
		}
		at := stamp(now)
		if err := tx.Exec(`INSERT INTO studios (name, purpose, provider_id, window_model, window_effort, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 'active', ?, ?)`,
			cleaned.Name, cleaned.Purpose, providerValue(cleaned.ProviderID), cleaned.WindowModel, cleaned.WindowEffort, at, at).Error; err != nil {
			if isUniqueViolation(err) {
				return studio.ErrNameTaken
			}
			return fmt.Errorf("create a studio: %w", err)
		}
		id, err := lastInsertID(tx)
		if err != nil {
			return err
		}
		if err := replaceProjects(tx, id, cleaned.ProjectIDs); err != nil {
			return err
		}
		created = studio.Studio{
			ID: id, Name: cleaned.Name, Purpose: cleaned.Purpose, ProviderID: providerPointer(cleaned.ProviderID), ProjectIDs: nonNil(cleaned.ProjectIDs),
			WindowModel: cleaned.WindowModel, WindowEffort: cleaned.WindowEffort, Status: studio.StatusActive, CreatedAt: now, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return studio.Studio{}, err
	}
	return created, nil
}

// providerValue is the provider id to store: NULL for none.
func providerValue(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func providerPointer(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}

func nonNil(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// replaceProjects makes projectIDs the projects of the studio; a project that does not exist is ErrProjectNotFound.
func replaceProjects(tx *gorm.DB, studioID int64, projectIDs []int64) error {
	if err := tx.Exec(`DELETE FROM studio_projects WHERE studio_id = ?`, studioID).Error; err != nil {
		return fmt.Errorf("clear the projects of studio %d: %w", studioID, err)
	}
	for _, projectID := range projectIDs {
		if err := tx.Exec(`INSERT INTO studio_projects (studio_id, project_id) VALUES (?, ?)`, studioID, projectID).Error; err != nil {
			return translateForeignKey(fmt.Errorf("add project %d to studio %d: %w", projectID, studioID, err), studio.ErrProjectNotFound)
		}
	}
	return nil
}

// projectsOf reads the project ids of the studios, ascending, by studio id.
func projectsOf(tx *gorm.DB, studioIDs ...int64) (map[int64][]int64, error) {
	var rows []struct {
		StudioID  int64
		ProjectID int64
	}
	statement := `SELECT studio_id, project_id FROM studio_projects ORDER BY studio_id, project_id`
	arguments := []any{}
	if len(studioIDs) > 0 {
		statement = `SELECT studio_id, project_id FROM studio_projects WHERE studio_id IN ? ORDER BY studio_id, project_id`
		arguments = append(arguments, studioIDs)
	}
	if err := tx.Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the projects of the studios: %w", err)
	}
	projects := map[int64][]int64{}
	for _, row := range rows {
		projects[row.StudioID] = append(projects[row.StudioID], row.ProjectID)
	}
	return projects, nil
}

// Studio implements studio.Repository.
func (repository *StudioRepository) Studio(ctx context.Context, id int64) (studio.Studio, error) {
	var rows []studioRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT `+studioColumns+` FROM studios WHERE id = ?`, id).Scan(&rows).Error; err != nil {
		return studio.Studio{}, fmt.Errorf("read studio %d: %w", id, err)
	}
	if len(rows) == 0 {
		return studio.Studio{}, studio.ErrNotFound
	}
	projects, err := projectsOf(repository.db.WithContext(ctx), id)
	if err != nil {
		return studio.Studio{}, err
	}
	found := rows[0].studio()
	found.ProjectIDs = nonNil(projects[id])
	return found, nil
}

// Studios implements studio.Repository.
func (repository *StudioRepository) Studios(ctx context.Context) ([]studio.Studio, error) {
	var rows []studioRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT ` + studioColumns + ` FROM studios ORDER BY id`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list studios: %w", err)
	}
	projects, err := projectsOf(repository.db.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	studios := make([]studio.Studio, 0, len(rows))
	for _, row := range rows {
		found := row.studio()
		found.ProjectIDs = nonNil(projects[row.ID])
		studios = append(studios, found)
	}
	return studios, nil
}

// UpdateStudio implements studio.Repository.
func (repository *StudioRepository) UpdateStudio(ctx context.Context, id int64, edit studio.Edit, now time.Time) (studio.Studio, error) {
	cleaned, err := edit.Clean()
	if err != nil {
		return studio.Studio{}, err
	}
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE studios SET purpose = ?, provider_id = ?, window_model = ?, window_effort = ?, updated_at = ? WHERE id = ?`,
			cleaned.Purpose, providerValue(cleaned.ProviderID), cleaned.WindowModel, cleaned.WindowEffort, stamp(now), id)
		if result.Error != nil {
			return fmt.Errorf("update studio %d: %w", id, result.Error)
		}
		if result.RowsAffected != 1 {
			return studio.ErrNotFound
		}
		return replaceProjects(tx, id, cleaned.ProjectIDs)
	})
	if err != nil {
		return studio.Studio{}, err
	}
	return repository.Studio(ctx, id)
}

// SetStudioStatus implements studio.Repository.
func (repository *StudioRepository) SetStudioStatus(ctx context.Context, id int64, status studio.Status, now time.Time) (studio.Studio, error) {
	if !status.Valid() {
		return studio.Studio{}, fmt.Errorf("set the status of studio %d: unknown status %q", id, status)
	}
	result := repository.db.WithContext(ctx).Exec(`UPDATE studios SET status = ?, updated_at = ? WHERE id = ?`, string(status), stamp(now), id)
	if result.Error != nil {
		return studio.Studio{}, fmt.Errorf("set the status of studio %d: %w", id, result.Error)
	}
	if result.RowsAffected != 1 {
		return studio.Studio{}, studio.ErrNotFound
	}
	return repository.Studio(ctx, id)
}

// count reads one number of a statement that selects count(*).
func count(tx *gorm.DB, statement string, arguments ...any) (int, error) {
	var number int
	if err := tx.Raw(statement, arguments...).Scan(&number).Error; err != nil {
		return 0, fmt.Errorf("count the studio sessions: %w", err)
	}
	return number, nil
}

// OpenSession implements studio.Repository. The check and the insert are one transaction, which takes the write lock
// first; the unique index on running PMs is the last guard of the PM check.
func (repository *StudioRepository) OpenSession(ctx context.Context, newSession studio.NewSession, now time.Time) (studio.Session, error) {
	taskText, err := studio.CleanTask(newSession.TaskText)
	if err != nil {
		return studio.Session{}, err
	}
	newSession.TaskText = taskText
	var opened studio.Session
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if exists, err := count(tx, `SELECT count(*) FROM studios WHERE id = ?`, newSession.StudioID); err != nil || exists == 0 {
			if err != nil {
				return err
			}
			return studio.ErrNotFound
		}
		if err := checkOpen(tx, newSession); err != nil {
			return err
		}
		opened, err = insertSession(tx, newSession, now)
		if isUniqueViolation(err) && newSession.Role == studio.RolePM {
			return studio.ErrPMRunning
		}
		return err
	})
	if err != nil {
		return studio.Session{}, err
	}
	return opened, nil
}

// checkOpen is the error of the rule the new session breaks: a second running PM, or a sub-worker whose worker is not a
// running worker of the same studio and task.
func checkOpen(tx *gorm.DB, newSession studio.NewSession) error {
	switch newSession.Role {
	case studio.RolePM:
		if newSession.ParentID != nil || newSession.TaskID != nil {
			return fmt.Errorf("open a studio PM: a PM has no parent and no task")
		}
		pms, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE studio_id = ? AND role = 'window' AND ended_at IS NULL`, newSession.StudioID)
		if err != nil {
			return err
		}
		if pms > 0 {
			return studio.ErrPMRunning
		}
	case studio.RoleWorker:
		if newSession.ParentID == nil || newSession.TaskID == nil {
			return studio.ErrParentEnded
		}
		parents, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE id = ? AND studio_id = ? AND role = 'worker' AND task_id = ? AND ended_at IS NULL`,
			*newSession.ParentID, newSession.StudioID, *newSession.TaskID)
		if err != nil {
			return err
		}
		if parents == 0 {
			return studio.ErrParentEnded
		}
	default:
		return fmt.Errorf("open a studio session: unknown role %q", newSession.Role)
	}
	return nil
}

// insertSession stores a running session.
func insertSession(tx *gorm.DB, newSession studio.NewSession, now time.Time) (studio.Session, error) {
	at := stamp(now)
	title := studio.TaskTitle(newSession.TaskText)
	if err := tx.Exec(`INSERT INTO studio_sessions (studio_id, role, parent_id, task_id, task, task_text, model, effort, status, started_at, last_event_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'running', ?, ?)`,
		newSession.StudioID, string(newSession.Role), newSession.ParentID, newSession.TaskID, title, newSession.TaskText, newSession.Model, newSession.Effort, at, at).Error; err != nil {
		if isUniqueViolation(err) {
			return studio.Session{}, err
		}
		return studio.Session{}, fmt.Errorf("open a studio session: %w", err)
	}
	id, err := lastInsertID(tx)
	if err != nil {
		return studio.Session{}, err
	}
	return studio.Session{
		ID: id, StudioID: newSession.StudioID, Role: newSession.Role, ParentID: newSession.ParentID, TaskID: newSession.TaskID, Task: title,
		TaskText: newSession.TaskText, Model: newSession.Model, Effort: newSession.Effort, Status: studio.SessionRunning, StartedAt: now, LastEventAt: now,
	}, nil
}

func (repository *StudioRepository) sessions(ctx context.Context, statement string, arguments ...any) ([]studio.Session, error) {
	var rows []studioSessionRow
	if err := repository.db.WithContext(ctx).Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read studio sessions: %w", err)
	}
	sessions := make([]studio.Session, 0, len(rows))
	for _, row := range rows {
		sessions = append(sessions, row.session())
	}
	return sessions, nil
}

// Session implements studio.Repository.
func (repository *StudioRepository) Session(ctx context.Context, id int64) (studio.Session, error) {
	sessions, err := repository.sessions(ctx, `SELECT `+sessionColumns+` FROM studio_sessions WHERE id = ?`, id)
	if err != nil {
		return studio.Session{}, err
	}
	if len(sessions) == 0 {
		return studio.Session{}, studio.ErrNotFound
	}
	return sessions[0], nil
}

// Sessions implements studio.Repository.
func (repository *StudioRepository) Sessions(ctx context.Context, studioID int64) ([]studio.Session, error) {
	return repository.sessions(ctx, `SELECT `+sessionColumns+` FROM studio_sessions WHERE studio_id = ? ORDER BY id`, studioID)
}

// TaskSessions implements studio.Repository.
func (repository *StudioRepository) TaskSessions(ctx context.Context, taskID int64) ([]studio.Session, error) {
	return repository.sessions(ctx, `SELECT `+sessionColumns+` FROM studio_sessions WHERE task_id = ? ORDER BY id`, taskID)
}

// RunningSessions implements studio.Repository.
func (repository *StudioRepository) RunningSessions(ctx context.Context) ([]studio.Session, error) {
	return repository.sessions(ctx, `SELECT `+sessionColumns+` FROM studio_sessions WHERE ended_at IS NULL ORDER BY id`)
}

// SetStatus implements studio.Repository.
func (repository *StudioRepository) SetStatus(ctx context.Context, id int64, status studio.SessionStatus, now time.Time) (bool, error) {
	if !status.Valid() {
		return false, fmt.Errorf("set the status of studio session %d: unknown status %q", id, status)
	}
	var result *gorm.DB
	if status.Ended() {
		result = repository.db.WithContext(ctx).Exec(`UPDATE studio_sessions SET status = ?, ended_at = ? WHERE id = ? AND ended_at IS NULL`, string(status), stamp(now), id)
	} else {
		result = repository.db.WithContext(ctx).Exec(`UPDATE studio_sessions SET status = ? WHERE id = ? AND ended_at IS NULL`, string(status), id)
	}
	if result.Error != nil {
		return false, fmt.Errorf("set the status of studio session %d: %w", id, result.Error)
	}
	return result.RowsAffected == 1, nil
}

// EndSession implements studio.Repository.
func (repository *StudioRepository) EndSession(ctx context.Context, id int64, status studio.SessionStatus, last *studio.Event, now time.Time) (bool, error) {
	if !status.Ended() {
		return false, fmt.Errorf("end studio session %d: status %q is not an ended one", id, status)
	}
	if last != nil {
		if err := last.Validate(); err != nil {
			return false, err
		}
	}
	ended := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE studio_sessions SET status = ?, ended_at = ? WHERE id = ? AND ended_at IS NULL`, string(status), stamp(now), id)
		if result.Error != nil {
			return fmt.Errorf("end studio session %d: %w", id, result.Error)
		}
		if result.RowsAffected != 1 {
			return nil
		}
		ended = true
		if last == nil {
			return nil
		}
		_, err := insertEvent(tx, *last)
		return err
	})
	if err != nil {
		return false, err
	}
	return ended, nil
}

// SetAgentSession implements studio.Repository.
func (repository *StudioRepository) SetAgentSession(ctx context.Context, id int64, agentSessionID string) error {
	if err := repository.db.WithContext(ctx).Exec(`UPDATE studio_sessions SET acp_session_id = ? WHERE id = ?`, agentSessionID, id).Error; err != nil {
		return fmt.Errorf("record the agent session of studio session %d: %w", id, err)
	}
	return nil
}

// insertEvent stores the event and moves the last event time of its session forward; it returns the new id.
func insertEvent(tx *gorm.DB, event studio.Event) (int64, error) {
	at := stamp(event.CreatedAt)
	var session any
	if event.SessionID > 0 {
		session = event.SessionID
	}
	if err := tx.Exec(`INSERT INTO studio_events (studio_id, session_id, task_id, kind, summary, report_json, detail_json, needs_decision, read_at, notify, delivered_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.StudioID, session, event.TaskID, string(event.Kind), event.Summary, event.ReportJSON, event.DetailJSON, event.NeedsDecision, optionalStamp(event.ReadAt),
		event.Notify, optionalStamp(event.DeliveredAt), at).Error; err != nil {
		return 0, fmt.Errorf("store a studio event: %w", err)
	}
	id, err := lastInsertID(tx)
	if err != nil {
		return 0, err
	}
	if event.SessionID > 0 {
		if err := tx.Exec(`UPDATE studio_sessions SET last_event_at = ? WHERE id = ? AND last_event_at < ?`, at, event.SessionID, at).Error; err != nil {
			return 0, fmt.Errorf("move the last event of studio session %d: %w", event.SessionID, err)
		}
	}
	return id, nil
}

// AppendEvent implements studio.Repository.
func (repository *StudioRepository) AppendEvent(ctx context.Context, event studio.Event) (studio.Event, error) {
	if err := event.Validate(); err != nil {
		return studio.Event{}, err
	}
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) (err error) {
		event.ID, err = insertEvent(tx, event)
		return err
	})
	if err != nil {
		return studio.Event{}, err
	}
	return event, nil
}

func (repository *StudioRepository) events(ctx context.Context, statement string, arguments ...any) ([]studio.Event, error) {
	var rows []studioEventRow
	if err := repository.db.WithContext(ctx).Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read studio events: %w", err)
	}
	events := make([]studio.Event, 0, len(rows))
	for _, row := range rows {
		events = append(events, row.event())
	}
	return events, nil
}

// Events implements studio.Repository.
func (repository *StudioRepository) Events(ctx context.Context, sessionID int64) ([]studio.Event, error) {
	return repository.events(ctx, `SELECT `+eventColumns+` FROM studio_events WHERE session_id = ? ORDER BY id`, sessionID)
}

// TaskEvents implements studio.Repository.
func (repository *StudioRepository) TaskEvents(ctx context.Context, taskID int64) ([]studio.Event, error) {
	return repository.events(ctx, `SELECT `+eventColumns+` FROM studio_events WHERE task_id = ? ORDER BY id`, taskID)
}

// Undelivered implements studio.Repository.
func (repository *StudioRepository) Undelivered(ctx context.Context) ([]studio.Event, error) {
	return repository.events(ctx, `SELECT `+eventColumns+` FROM studio_events WHERE notify = 1 AND delivered_at IS NULL ORDER BY id`)
}

// QuestionDelivered implements studio.Repository.
func (repository *StudioRepository) QuestionDelivered(ctx context.Context, taskID int64, askedAt time.Time) (*time.Time, error) {
	events, err := repository.events(ctx, `SELECT `+eventColumns+` FROM studio_events
		WHERE task_id = ? AND kind = 'asked' AND notify = 1 AND created_at >= ? ORDER BY id DESC LIMIT 1`, taskID, stamp(askedAt))
	if err != nil || len(events) == 0 {
		return nil, err
	}
	return events[0].DeliveredAt, nil
}

// Unread implements studio.Repository.
func (repository *StudioRepository) Unread(ctx context.Context) ([]studio.Unread, error) {
	var rows []struct {
		StudioID int64
		TaskID   int64
	}
	if err := repository.db.WithContext(ctx).Raw(`SELECT studio_id, task_id FROM studio_events WHERE kind = 'report' AND read_at IS NULL AND task_id IS NOT NULL ORDER BY id`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list the unread studio reports: %w", err)
	}
	unread := make([]studio.Unread, 0, len(rows))
	for _, row := range rows {
		unread = append(unread, studio.Unread{StudioID: row.StudioID, TaskID: row.TaskID})
	}
	return unread, nil
}

// MarkRead implements studio.Repository.
func (repository *StudioRepository) MarkRead(ctx context.Context, taskID int64, now time.Time) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE studio_events SET read_at = ? WHERE task_id = ? AND kind = 'report' AND read_at IS NULL`, stamp(now), taskID)
	if result.Error != nil {
		return false, fmt.Errorf("mark the report of studio task %d read: %w", taskID, result.Error)
	}
	return result.RowsAffected > 0, nil
}

// MarkStudioRead implements studio.Repository.
func (repository *StudioRepository) MarkStudioRead(ctx context.Context, studioID int64, now time.Time) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE studio_events SET read_at = ? WHERE studio_id = ? AND kind = 'report' AND read_at IS NULL`, stamp(now), studioID)
	if result.Error != nil {
		return false, fmt.Errorf("mark the reports of studio %d read: %w", studioID, result.Error)
	}
	return result.RowsAffected > 0, nil
}

// MarkDelivered implements studio.Repository.
func (repository *StudioRepository) MarkDelivered(ctx context.Context, eventID int64, now time.Time) (bool, error) {
	result := repository.db.WithContext(ctx).Exec(`UPDATE studio_events SET delivered_at = ? WHERE id = ? AND notify = 1 AND delivered_at IS NULL`, stamp(now), eventID)
	if result.Error != nil {
		return false, fmt.Errorf("mark studio notice %d delivered: %w", eventID, result.Error)
	}
	return result.RowsAffected == 1, nil
}
