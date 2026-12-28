package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"telebrain/database/models"
	"telebrain/domain/studio"

	"gorm.io/gorm"
)

type studioTaskRow struct {
	ID              int64
	StudioID        int64
	Title           string
	TaskText        string
	Model           string
	Effort          string
	Status          string
	StepsJSON       string `gorm:"column:steps_json"`
	Question        string
	OptionsJSON     *string `gorm:"column:options_json"`
	AskedAt         *models.Time
	Answer          *int
	WaitedSeconds   int64
	ResultEventID   *int64
	SourceMessageID *int64
	SourceRole      *string
	CreatedAt       models.Time
	StartedAt       *models.Time
	EndedAt         *models.Time
	CompletedAt     *models.Time
}

func (row studioTaskRow) task() studio.Task {
	task := studio.Task{
		ID: row.ID, StudioID: row.StudioID, Title: row.Title, TaskText: row.TaskText, Model: row.Model, Effort: row.Effort,
		Status: studio.TaskStatus(row.Status), Steps: []studio.Step{}, Question: row.Question, Answer: row.Answer, WaitedSeconds: row.WaitedSeconds,
		ResultEventID: row.ResultEventID, SourceMessageID: row.SourceMessageID, CreatedAt: row.CreatedAt.Time,
	}
	if row.SourceRole != nil {
		task.SourceRole = studio.MessageRole(*row.SourceRole)
	}
	_ = json.Unmarshal([]byte(row.StepsJSON), &task.Steps)
	if row.OptionsJSON != nil {
		_ = json.Unmarshal([]byte(*row.OptionsJSON), &task.Options)
	}
	task.AskedAt = timeOf(row.AskedAt)
	task.StartedAt = timeOf(row.StartedAt)
	task.EndedAt = timeOf(row.EndedAt)
	task.CompletedAt = timeOf(row.CompletedAt)
	return task
}

func timeOf(at *models.Time) *time.Time {
	if at == nil {
		return nil
	}
	value := at.Time
	return &value
}

type studioMessageRow struct {
	ID            int64
	StudioID      int64
	Role          string
	Body          string
	TaskIDsJSON   string `gorm:"column:task_ids_json"`
	HomeMessageID *int64
	QuotedJSON    string `gorm:"column:quoted_json"`
	SaidAt        models.Time
	CreatedAt     models.Time
}

func (row studioMessageRow) message() studio.Message {
	message := studio.Message{
		ID: row.ID, StudioID: row.StudioID, Role: studio.MessageRole(row.Role), Body: row.Body, TaskIDs: []int64{}, HomeMessageID: row.HomeMessageID,
		Quoted: []int64{}, SaidAt: row.SaidAt.Time, CreatedAt: row.CreatedAt.Time,
	}
	_ = json.Unmarshal([]byte(row.TaskIDsJSON), &message.TaskIDs)
	_ = json.Unmarshal([]byte(row.QuotedJSON), &message.Quoted)
	return message
}

type studioLogRow struct {
	ID        int64
	SessionID int64
	Kind      string
	Body      string
	Sub       bool
	CreatedAt models.Time
}

const (
	taskColumns = `id, studio_id, title, task_text, model, effort, status, steps_json, question, options_json, asked_at, answer, waited_seconds,
		result_event_id, source_message_id, (SELECT m.role FROM studio_messages m WHERE m.id = studio_tasks.source_message_id) AS source_role,
		created_at, started_at, ended_at, completed_at`
	// reviewing selects the done tasks that wait for the owner to mark them complete.
	reviewing      = `(status = 'done' AND completed_at IS NULL)`
	messageColumns = `id, studio_id, role, body, task_ids_json, home_message_id, quoted_json, said_at, created_at`
	// slotTasks counts the tasks of a studio that hold a slot: running or waiting for the owner, with a worker that runs.
	slotTasks = `SELECT count(*) FROM studio_tasks t WHERE t.studio_id = ? AND t.status IN ('running','needs_you')
		AND EXISTS (SELECT 1 FROM studio_sessions s WHERE s.task_id = t.id AND s.role = 'worker' AND s.ended_at IS NULL)`
)

func mustJSON(value any) string {
	text, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(text)
}

// cutSummary is the text on one line cut to the summary limit of an event; blank is the fallback.
func cutSummary(text, fallback string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		text = fallback
	}
	if runes := []rune(text); len(runes) > studio.MaxSummaryChars {
		return string(runes[:studio.MaxSummaryChars])
	}
	return text
}

func readTask(tx *gorm.DB, id int64) (studio.Task, error) {
	var rows []studioTaskRow
	if err := tx.Raw(`SELECT `+taskColumns+` FROM studio_tasks WHERE id = ?`, id).Scan(&rows).Error; err != nil {
		return studio.Task{}, fmt.Errorf("read studio task %d: %w", id, err)
	}
	if len(rows) == 0 {
		return studio.Task{}, studio.ErrNotFound
	}
	return rows[0].task(), nil
}

func (repository *StudioRepository) tasks(ctx context.Context, statement string, arguments ...any) ([]studio.Task, error) {
	var rows []studioTaskRow
	if err := repository.db.WithContext(ctx).Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read studio tasks: %w", err)
	}
	tasks := make([]studio.Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, row.task())
	}
	return tasks, nil
}

// CreateTask implements studio.Repository.
func (repository *StudioRepository) CreateTask(ctx context.Context, newTask studio.NewTask, pmSessionID int64, now time.Time) (studio.Task, error) {
	cleaned, err := newTask.Clean()
	if err != nil {
		return studio.Task{}, err
	}
	var created studio.Task
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if exists, err := count(tx, `SELECT count(*) FROM studios WHERE id = ?`, cleaned.StudioID); err != nil || exists == 0 {
			if err != nil {
				return err
			}
			return studio.ErrNotFound
		}
		if err := tx.Exec(`INSERT INTO studio_tasks (studio_id, title, task_text, model, effort, status, source_message_id, created_at) VALUES (?, ?, ?, ?, ?, 'queued', ?, ?)`,
			cleaned.StudioID, cleaned.Title, cleaned.TaskText, cleaned.Model, cleaned.Effort, nilIfZero(cleaned.SourceMessageID), stamp(now)).Error; err != nil {
			return fmt.Errorf("create a studio task: %w", err)
		}
		id, err := lastInsertID(tx)
		if err != nil {
			return err
		}
		if _, err := insertEvent(tx, studio.Event{StudioID: cleaned.StudioID, SessionID: pmSessionID, TaskID: &id, Kind: studio.EventAssigned, Summary: cutSummary(cleaned.Title, "任務"), CreatedAt: now}); err != nil {
			return err
		}
		created, err = readTask(tx, id)
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return created, nil
}

// StartNext implements studio.Repository.
func (repository *StudioRepository) StartNext(ctx context.Context, studioID int64, limits studio.Limits, now time.Time) (studio.Started, bool, error) {
	var started studio.Started
	found := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		paused, err := count(tx, `SELECT count(*) FROM studios WHERE id = ? AND status = 'paused'`, studioID)
		if err != nil || paused > 0 {
			return err
		}
		holding, err := count(tx, slotTasks, studioID)
		if err != nil {
			return err
		}
		if holding >= limits.TasksPerStudio {
			return nil
		}
		var next []int64
		if err := tx.Raw(`SELECT id FROM studio_tasks WHERE studio_id = ? AND status = 'queued' ORDER BY created_at, id LIMIT 1`, studioID).Scan(&next).Error; err != nil {
			return fmt.Errorf("read the queued tasks of studio %d: %w", studioID, err)
		}
		if len(next) == 0 {
			return nil
		}
		var pms []int64
		if err := tx.Raw(`SELECT id FROM studio_sessions WHERE studio_id = ? AND role = 'window' ORDER BY id DESC LIMIT 1`, studioID).Scan(&pms).Error; err != nil {
			return fmt.Errorf("read the PM of studio %d: %w", studioID, err)
		}
		if len(pms) == 0 {
			return fmt.Errorf("start a task of studio %d: the studio has no PM session", studioID)
		}
		if err := tx.Exec(`UPDATE studio_tasks SET status = 'running', started_at = ? WHERE id = ? AND status = 'queued'`, stamp(now), next[0]).Error; err != nil {
			return fmt.Errorf("start studio task %d: %w", next[0], err)
		}
		task, err := readTask(tx, next[0])
		if err != nil {
			return err
		}
		earlier, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE task_id = ? AND role = 'worker'`, task.ID)
		if err != nil {
			return err
		}
		worker, err := insertSession(tx, studio.NewSession{
			StudioID: studioID, Role: studio.RoleWorker, ParentID: &pms[0], TaskID: &task.ID, TaskText: task.TaskText, Model: task.Model, Effort: task.Effort,
		}, now)
		if err != nil {
			return err
		}
		summary := "worker 開始"
		if earlier > 0 {
			summary = "接續"
		}
		if _, err := insertEvent(tx, studio.Event{StudioID: studioID, SessionID: worker.ID, TaskID: &task.ID, Kind: studio.EventStarted, Summary: summary, CreatedAt: now}); err != nil {
			return err
		}
		started, found = studio.Started{Task: task, Worker: worker}, true
		return nil
	})
	if err != nil {
		return studio.Started{}, false, err
	}
	return started, found, nil
}

// resumable is the task of id when it is stopped or a restart interrupted its last worker session;
// *studio.NotResumableError for any other task.
func resumable(tx *gorm.DB, taskID int64) (studio.Task, error) {
	task, err := readTask(tx, taskID)
	if err != nil {
		return studio.Task{}, err
	}
	if task.Status == studio.TaskStopped {
		return task, nil
	}
	if task.Status != studio.TaskFailed {
		return task, &studio.NotResumableError{Status: task.Status}
	}
	// a sub-worker is a session whose parent is a session of the same task
	interrupted, err := count(tx, `SELECT count(*) FROM studio_events WHERE kind = 'interrupted' AND session_id =
		(SELECT max(id) FROM studio_sessions WHERE task_id = ? AND role = 'worker'
			AND parent_id NOT IN (SELECT id FROM studio_sessions WHERE task_id = ?))`, taskID, taskID)
	if err != nil {
		return task, err
	}
	if interrupted == 0 {
		return task, &studio.NotResumableError{Status: task.Status}
	}
	return task, nil
}

// openQuestion is the question a task waited on when it was interrupted or stopped, and when it was asked: that of its last asked
// event when no answered event follows it.
func openQuestion(tx *gorm.DB, taskID int64) (studio.AskedDetail, time.Time, bool, error) {
	var rows []studioEventRow
	if err := tx.Raw(`SELECT `+eventColumns+` FROM studio_events WHERE task_id = ? AND kind IN ('asked','answered') ORDER BY id DESC LIMIT 1`, taskID).Scan(&rows).Error; err != nil {
		return studio.AskedDetail{}, time.Time{}, false, fmt.Errorf("read the question of studio task %d: %w", taskID, err)
	}
	if len(rows) == 0 || rows[0].Kind != string(studio.EventAsked) || rows[0].DetailJSON == nil {
		return studio.AskedDetail{}, time.Time{}, false, nil
	}
	var asked studio.AskedDetail
	if err := json.Unmarshal([]byte(*rows[0].DetailJSON), &asked); err != nil || asked.Question == "" || len(asked.Options) == 0 {
		return studio.AskedDetail{}, time.Time{}, false, nil
	}
	return asked, rows[0].CreatedAt.Time, true, nil
}

// Resumable implements studio.Repository.
func (repository *StudioRepository) Resumable(ctx context.Context, taskID int64) (bool, error) {
	_, err := resumable(repository.db.WithContext(ctx), taskID)
	var refused *studio.NotResumableError
	if errors.As(err, &refused) {
		return false, nil
	}
	return err == nil, err
}

// ResumeTask implements studio.Repository.
func (repository *StudioRepository) ResumeTask(ctx context.Context, taskID int64, now time.Time) (studio.Task, error) {
	var resumed studio.Task
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := resumable(tx, taskID)
		if err != nil {
			return err
		}
		asked, askedAt, waiting, err := openQuestion(tx, taskID)
		if err != nil {
			return err
		}
		if waiting {
			err = tx.Exec(`UPDATE studio_tasks SET status = 'needs_you', question = ?, options_json = ?, asked_at = ?, started_at = ?, ended_at = NULL, waited_seconds = 0, answer = NULL, result_event_id = NULL WHERE id = ?`,
				asked.Question, mustJSON(asked.Options), stamp(askedAt), stamp(now), taskID).Error
			if err == nil {
				// no worker opens, so the resume is recorded here
				_, err = insertEvent(tx, studio.Event{StudioID: task.StudioID, TaskID: &taskID, Kind: studio.EventStarted, Summary: "接續（等擁有者回答）", CreatedAt: now})
			}
		} else {
			err = tx.Exec(`UPDATE studio_tasks SET status = 'queued', started_at = NULL, ended_at = NULL, waited_seconds = 0, answer = NULL, result_event_id = NULL WHERE id = ?`, taskID).Error
		}
		if err != nil {
			return fmt.Errorf("resume studio task %d: %w", taskID, err)
		}
		resumed, err = readTask(tx, taskID)
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return resumed, nil
}

// Task implements studio.Repository.
func (repository *StudioRepository) Task(ctx context.Context, id int64) (studio.Task, error) {
	return readTask(repository.db.WithContext(ctx), id)
}

// Tasks implements studio.Repository.
func (repository *StudioRepository) Tasks(ctx context.Context, studioID int64) ([]studio.Task, error) {
	return repository.tasks(ctx, `SELECT `+taskColumns+` FROM studio_tasks WHERE studio_id = ? ORDER BY id`, studioID)
}

// OpenTasks implements studio.Repository.
func (repository *StudioRepository) OpenTasks(ctx context.Context) ([]studio.Task, error) {
	return repository.tasks(ctx, `SELECT `+taskColumns+` FROM studio_tasks WHERE status IN ('running','needs_you') OR `+reviewing+` ORDER BY id`)
}

// QueuedStudios implements studio.Repository.
func (repository *StudioRepository) QueuedStudios(ctx context.Context) ([]int64, error) {
	var ids []int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT DISTINCT studio_id FROM studio_tasks WHERE status = 'queued' ORDER BY studio_id`).Scan(&ids).Error; err != nil {
		return nil, fmt.Errorf("read the studios with queued tasks: %w", err)
	}
	return ids, nil
}

// openTaskError is the error of a write that needs an open task, for the task as it is.
func openTaskError(tx *gorm.DB, id int64) error {
	task, err := readTask(tx, id)
	if err != nil {
		return err
	}
	if task.Status == studio.TaskNeedsYou {
		return studio.ErrQuestionPending
	}
	return studio.ErrTaskNotOpen
}

// SetSteps implements studio.Repository.
func (repository *StudioRepository) SetSteps(ctx context.Context, taskID, sessionID int64, steps []studio.Step, now time.Time) (studio.Task, error) {
	cleaned, err := studio.CleanSteps(steps)
	if err != nil {
		return studio.Task{}, err
	}
	var updated studio.Task
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE studio_tasks SET steps_json = ? WHERE id = ? AND status IN ('running','needs_you')`, mustJSON(cleaned), taskID)
		if result.Error != nil {
			return fmt.Errorf("set the steps of studio task %d: %w", taskID, result.Error)
		}
		if result.RowsAffected != 1 {
			if _, err := readTask(tx, taskID); err != nil {
				return err
			}
			return studio.ErrTaskNotOpen
		}
		if updated, err = readTask(tx, taskID); err != nil {
			return err
		}
		done := 0
		for _, step := range cleaned {
			if step.Mark == studio.StepDone {
				done++
			}
		}
		_, err = insertEvent(tx, studio.Event{StudioID: updated.StudioID, SessionID: sessionID, TaskID: &taskID, Kind: studio.EventSteps,
			Summary: fmt.Sprintf("步驟 %d 項，完成 %d 項", len(cleaned), done), CreatedAt: now})
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return updated, nil
}

// Ask implements studio.Repository.
func (repository *StudioRepository) Ask(ctx context.Context, taskID, sessionID int64, question string, options []studio.Option, now time.Time) (studio.Task, error) {
	question, cleaned, err := studio.CleanQuestion(question, options)
	if err != nil {
		return studio.Task{}, err
	}
	var updated studio.Task
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE studio_tasks SET status = 'needs_you', question = ?, options_json = ?, asked_at = ? WHERE id = ? AND status = 'running'`,
			question, mustJSON(cleaned), stamp(now), taskID)
		if result.Error != nil {
			return fmt.Errorf("ask on studio task %d: %w", taskID, result.Error)
		}
		if result.RowsAffected != 1 {
			return openTaskError(tx, taskID)
		}
		if updated, err = readTask(tx, taskID); err != nil {
			return err
		}
		asked := studio.Event{StudioID: updated.StudioID, SessionID: sessionID, TaskID: &taskID, Kind: studio.EventAsked, Summary: cutSummary(question, "問題"), CreatedAt: now}
		// the detail keeps the question and options for ResumeTask
		detail := studio.AskedDetail{Question: question, Options: cleaned}.JSON()
		asked.DetailJSON = &detail
		_, err = insertEvent(tx, asked)
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return updated, nil
}

// Answer implements studio.Repository.
func (repository *StudioRepository) Answer(ctx context.Context, draft studio.AnswerDraft, now time.Time) (studio.Task, error) {
	taskID, choice := draft.TaskID, draft.Choice
	var updated studio.Task
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if draft.DecisionID != 0 {
			if waiting, err := waitsOn(tx, taskID, draft.DecisionID); err != nil {
				return err
			} else if !waiting {
				return studio.ErrDecisionHandled
			}
		}
		task, err := readTask(tx, taskID)
		if err != nil {
			return err
		}
		if task.Status != studio.TaskNeedsYou || task.AskedAt == nil {
			return studio.ErrNoQuestion
		}
		if choice != nil && (*choice < 0 || *choice >= len(task.Options)) {
			return studio.ErrChoice
		}
		waited := int64(max(0, now.Sub(*task.AskedAt)/time.Second))
		answer := task.Answer
		if choice != nil {
			answer = choice
		}
		workers, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE task_id = ? AND ended_at IS NULL`, taskID)
		if err != nil {
			return err
		}
		var result *gorm.DB
		if workers > 0 {
			result = tx.Exec(`UPDATE studio_tasks SET status = 'running', question = '', options_json = NULL, asked_at = NULL, answer = ?, waited_seconds = waited_seconds + ?
				WHERE id = ? AND status = 'needs_you'`, answer, waited, taskID)
		} else {
			// a resumed task that waited: its worker is started from the queue
			result = tx.Exec(`UPDATE studio_tasks SET status = 'queued', started_at = NULL, question = '', options_json = NULL, asked_at = NULL, answer = ?
				WHERE id = ? AND status = 'needs_you'`, answer, taskID)
		}
		if result.Error != nil {
			return fmt.Errorf("answer studio task %d: %w", taskID, result.Error)
		}
		if result.RowsAffected != 1 {
			return studio.ErrNoQuestion
		}
		if updated, err = readTask(tx, taskID); err != nil {
			return err
		}
		_, err = insertEvent(tx, studio.Event{StudioID: task.StudioID, TaskID: &taskID, Kind: studio.EventAnswered, Summary: cutSummary(draft.Summary, "已回答"), CreatedAt: now})
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return updated, nil
}

// Rename implements studio.Repository.
func (repository *StudioRepository) Rename(ctx context.Context, taskID int64, title string, now time.Time) (studio.Task, error) {
	title, err := studio.CleanTitle(title)
	if err != nil {
		return studio.Task{}, err
	}
	var updated studio.Task
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Exec(`UPDATE studio_tasks SET title = ? WHERE id = ?`, title, taskID)
		if result.Error != nil {
			return fmt.Errorf("rename studio task %d: %w", taskID, result.Error)
		}
		if result.RowsAffected != 1 {
			return studio.ErrNotFound
		}
		if updated, err = readTask(tx, taskID); err != nil {
			return err
		}
		_, err = insertEvent(tx, studio.Event{StudioID: updated.StudioID, TaskID: &taskID, Kind: studio.EventRenamed, Summary: cutSummary("改名為「"+title+"」", "改名"), CreatedAt: now})
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return updated, nil
}

// endTask ends a task that has not ended, clearing its question; false when it had ended.
func endTask(tx *gorm.DB, taskID int64, status studio.TaskStatus, now time.Time) (bool, error) {
	if !status.Ended() {
		return false, fmt.Errorf("end studio task %d: status %q is not an ended one", taskID, status)
	}
	result := tx.Exec(`UPDATE studio_tasks SET status = ?, ended_at = ?, started_at = COALESCE(started_at, ?), question = '', options_json = NULL, asked_at = NULL WHERE id = ? AND ended_at IS NULL`,
		string(status), stamp(now), stamp(now), taskID)
	if result.Error != nil {
		return false, fmt.Errorf("end studio task %d: %w", taskID, result.Error)
	}
	return result.RowsAffected == 1, nil
}

// StopTask implements studio.Repository.
func (repository *StudioRepository) StopTask(ctx context.Context, draft studio.StopDraft, now time.Time) (studio.Stopped, bool, error) {
	var stopped studio.Stopped
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := readTask(tx, draft.TaskID)
		if err != nil {
			return err
		}
		waiting, err := awaitsReport(tx, task)
		if err != nil {
			return err
		}
		if waiting {
			return studio.ErrAwaitingReport
		}
		if changed, err = endTask(tx, task.ID, studio.TaskStopped, now); err != nil || !changed {
			return err
		}
		if _, err := insertEvent(tx, draft.Event(task.StudioID, now)); err != nil {
			return err
		}
		stopped.Task = task
		if len(draft.Owner) == 0 {
			return nil
		}
		quoted := make([]int64, 0, len(draft.Owner))
		for _, owner := range draft.Owner {
			copied, err := copyOwner(tx, task.StudioID, owner, now)
			if err != nil {
				return err
			}
			stopped.Copies = append(stopped.Copies, copied)
			quoted = append(quoted, copied.ID)
		}
		_, err = insertMessage(tx, studio.Message{
			StudioID: task.StudioID, Role: studio.MessageCoordinator, Body: studio.StopLine(task), TaskIDs: []int64{task.ID}, Quoted: quoted, SaidAt: now, CreatedAt: now,
		})
		return err
	})
	if err != nil {
		return studio.Stopped{}, false, err
	}
	return stopped, changed, nil
}

// awaitsReport tells whether a task runs with its newest worker ended done, so that it waits for the PM's report.
func awaitsReport(tx *gorm.DB, task studio.Task) (bool, error) {
	if task.Status != studio.TaskRunning {
		return false, nil
	}
	// a sub-worker is a session whose parent is a session of the same task
	done, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE status = 'done' AND id =
		(SELECT max(id) FROM studio_sessions WHERE task_id = ? AND role = 'worker'
			AND parent_id NOT IN (SELECT id FROM studio_sessions WHERE task_id = ?))`, task.ID, task.ID)
	return done > 0, err
}

// EndTask implements studio.Repository.
func (repository *StudioRepository) EndTask(ctx context.Context, taskID int64, status studio.TaskStatus, last studio.Event, now time.Time) (bool, error) {
	last.TaskID = &taskID
	if err := last.Validate(); err != nil {
		return false, err
	}
	ended := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		changed, err := endTask(tx, taskID, status, now)
		if err != nil || !changed {
			return err
		}
		ended = true
		_, err = insertEvent(tx, last)
		return err
	})
	return ended, err
}

// ReportTask implements studio.Repository.
func (repository *StudioRepository) ReportTask(ctx context.Context, taskID int64, report studio.Event, now time.Time) (bool, error) {
	report.TaskID = &taskID
	if err := report.Validate(); err != nil {
		return false, err
	}
	stored := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := readTask(tx, taskID)
		if err != nil {
			return err
		}
		// only a task whose worker has ended and that waits for its report takes one
		if task.ResultEventID != nil || task.Status != studio.TaskRunning {
			return nil
		}
		eventID, err := insertEvent(tx, report)
		if err != nil {
			return err
		}
		if _, err := endTask(tx, taskID, studio.TaskDone, now); err != nil {
			return err
		}
		if err := tx.Exec(`UPDATE studio_tasks SET result_event_id = ? WHERE id = ?`, eventID, taskID).Error; err != nil {
			return fmt.Errorf("keep the result of studio task %d: %w", taskID, err)
		}
		stored = true
		return nil
	})
	return stored, err
}

// CompleteTask implements studio.Repository.
func (repository *StudioRepository) CompleteTask(ctx context.Context, taskID int64, now time.Time) (studio.Task, bool, error) {
	var completed studio.Task
	changed := false
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := readTask(tx, taskID)
		if err != nil {
			return err
		}
		if task.Status != studio.TaskDone {
			return &studio.TaskStatusError{Status: task.Shown()}
		}
		result := tx.Exec(`UPDATE studio_tasks SET completed_at = ? WHERE id = ? AND `+reviewing, stamp(now), taskID)
		if result.Error != nil {
			return fmt.Errorf("complete studio task %d: %w", taskID, result.Error)
		}
		changed = result.RowsAffected == 1
		completed, err = readTask(tx, taskID)
		return err
	})
	if err != nil {
		return studio.Task{}, false, err
	}
	return completed, changed, nil
}

// ReopenTask implements studio.Repository.
func (repository *StudioRepository) ReopenTask(ctx context.Context, taskID int64, summary string, now time.Time) (studio.Task, error) {
	var reopened studio.Task
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		task, err := readTask(tx, taskID)
		if err != nil {
			return err
		}
		if !task.Reviewing() {
			return &studio.TaskStatusError{Status: task.Shown()}
		}
		result := tx.Exec(`UPDATE studio_tasks SET status = 'queued', started_at = NULL, ended_at = NULL, waited_seconds = 0, answer = NULL, result_event_id = NULL
			WHERE id = ? AND `+reviewing, taskID)
		if result.Error != nil {
			return fmt.Errorf("reopen studio task %d: %w", taskID, result.Error)
		}
		if result.RowsAffected != 1 {
			return &studio.TaskStatusError{Status: task.Shown()}
		}
		if _, err := insertEvent(tx, studio.Event{StudioID: task.StudioID, TaskID: &taskID, Kind: studio.EventQueued, Summary: cutSummary(summary, "擁有者要接著做"), CreatedAt: now}); err != nil {
			return err
		}
		reopened, err = readTask(tx, taskID)
		return err
	})
	if err != nil {
		return studio.Task{}, err
	}
	return reopened, nil
}

// deleteTaskSessions deletes the sessions of the tasks the condition selects, sub-workers before workers, whose ended_at
// is set; tasks are selected by "task_id IN (<condition>)".
func deleteTaskSessions(tx *gorm.DB, condition string, arguments ...any) (int64, error) {
	subs := tx.Exec(`DELETE FROM studio_sessions WHERE task_id IN (`+condition+`) AND ended_at IS NOT NULL
		AND parent_id IN (SELECT id FROM studio_sessions WHERE role = 'worker')`, arguments...)
	if subs.Error != nil {
		return 0, fmt.Errorf("delete studio sub-workers: %w", subs.Error)
	}
	workers := tx.Exec(`DELETE FROM studio_sessions WHERE task_id IN (`+condition+`) AND ended_at IS NOT NULL
		AND NOT EXISTS (SELECT 1 FROM studio_sessions child WHERE child.parent_id = studio_sessions.id)`, arguments...)
	if workers.Error != nil {
		return 0, fmt.Errorf("delete studio workers: %w", workers.Error)
	}
	return subs.RowsAffected + workers.RowsAffected, nil
}

// DeleteTask implements studio.Repository.
func (repository *StudioRepository) DeleteTask(ctx context.Context, taskID int64) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := readTask(tx, taskID); err != nil {
			return err
		}
		running, err := count(tx, `SELECT count(*) FROM studio_sessions WHERE task_id = ? AND ended_at IS NULL`, taskID)
		if err != nil {
			return err
		}
		if running > 0 {
			return fmt.Errorf("delete studio task %d: %d of its sessions still run", taskID, running)
		}
		if _, err := deleteTaskSessions(tx, `?`, taskID); err != nil {
			return err
		}
		if err := tx.Exec(`DELETE FROM studio_tasks WHERE id = ?`, taskID).Error; err != nil {
			return fmt.Errorf("delete studio task %d: %w", taskID, err)
		}
		return nil
	})
}

// AppendMessage implements studio.Repository.
func (repository *StudioRepository) AppendMessage(ctx context.Context, message studio.Message) (studio.Message, error) {
	body, err := studio.CleanMessage(message.Body)
	if err != nil {
		return studio.Message{}, err
	}
	ids, err := studio.CleanTaskIDs(message.TaskIDs)
	if err != nil {
		return studio.Message{}, err
	}
	if message.Role != studio.MessageOwner && message.Role != studio.MessagePM && message.Role != studio.MessageSystem && message.Role != studio.MessageCoordinator {
		return studio.Message{}, fmt.Errorf("store a studio message: unknown role %q", message.Role)
	}
	message.Body, message.TaskIDs = body, ids
	err = repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if exists, err := count(tx, `SELECT count(*) FROM studios WHERE id = ?`, message.StudioID); err != nil || exists == 0 {
			if err != nil {
				return err
			}
			return studio.ErrNotFound
		}
		if len(ids) > 0 {
			own, err := count(tx, `SELECT count(*) FROM studio_tasks WHERE studio_id = ? AND id IN ?`, message.StudioID, ids)
			if err != nil {
				return err
			}
			if own != len(ids) {
				return studio.ErrMessageTasks
			}
		}
		message.SaidAt = message.Said()
		message.ID, err = insertMessage(tx, message)
		return err
	})
	if err != nil {
		return studio.Message{}, err
	}
	return message, nil
}

// Messages implements studio.Repository.
func (repository *StudioRepository) Messages(ctx context.Context, studioID, beforeID int64, limit int) ([]studio.Message, error) {
	var rows []studioMessageRow
	statement := `SELECT ` + messageColumns + ` FROM studio_messages WHERE studio_id = ? ORDER BY id DESC LIMIT ?`
	arguments := []any{studioID, limit}
	if beforeID > 0 {
		statement = `SELECT ` + messageColumns + ` FROM studio_messages WHERE studio_id = ? AND id < ? ORDER BY id DESC LIMIT ?`
		arguments = []any{studioID, beforeID, limit}
	}
	if err := repository.db.WithContext(ctx).Raw(statement, arguments...).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the messages of studio %d: %w", studioID, err)
	}
	slices.Reverse(rows)
	messages := make([]studio.Message, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, row.message())
	}
	return messages, nil
}

type studioPMItemRow struct {
	ID              int64
	StudioID        int64
	Body            string
	DoneTask        *int64
	ReminderTask    *int64
	SourceMessageID *int64
	Handover        bool
	CreatedAt       models.Time
}

func zeroIfNil(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func nilIfZero(value int64) *int64 {
	if value == 0 {
		return nil
	}
	return &value
}

// QueuePM implements studio.Repository.
func (repository *StudioRepository) QueuePM(ctx context.Context, item studio.PMItem) (studio.PMItem, error) {
	var id int64
	id, err := queuePM(repository.db.WithContext(ctx), item)
	if err != nil {
		return studio.PMItem{}, err
	}
	item.ID = id
	return item, nil
}

func queuePM(tx *gorm.DB, item studio.PMItem) (int64, error) {
	var id int64
	if err := tx.Raw(`INSERT INTO studio_pm_queue (studio_id, body, done_task, reminder_task, source_message_id, handover, created_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		item.StudioID, item.Body, nilIfZero(item.DoneTask), nilIfZero(item.ReminderTask), nilIfZero(item.SourceMessageID), item.Handover, stamp(item.CreatedAt)).Scan(&id).Error; err != nil {
		return 0, fmt.Errorf("queue a prompt for the PM of studio %d: %w", item.StudioID, err)
	}
	return id, nil
}

// insertMessage stores a line of a PM conversation whose fields are checked and returns its id.
func insertMessage(tx *gorm.DB, message studio.Message) (int64, error) {
	quoted := message.Quoted
	if quoted == nil {
		quoted = []int64{}
	}
	taskIDs := message.TaskIDs
	if taskIDs == nil {
		taskIDs = []int64{}
	}
	if err := tx.Exec(`INSERT INTO studio_messages (studio_id, role, body, task_ids_json, home_message_id, quoted_json, said_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		message.StudioID, string(message.Role), message.Body, mustJSON(taskIDs), message.HomeMessageID, mustJSON(quoted), stamp(message.Said()), stamp(message.CreatedAt)).Error; err != nil {
		return 0, fmt.Errorf("store a studio message: %w", err)
	}
	return lastInsertID(tx)
}

// PMQueue implements studio.Repository.
func (repository *StudioRepository) PMQueue(ctx context.Context) ([]studio.PMItem, error) {
	var rows []studioPMItemRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT id, studio_id, body, done_task, reminder_task, source_message_id, handover, created_at FROM studio_pm_queue ORDER BY studio_id, id`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the prompts that wait for the PMs: %w", err)
	}
	items := make([]studio.PMItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, studio.PMItem{
			ID: row.ID, StudioID: row.StudioID, Body: row.Body, DoneTask: zeroIfNil(row.DoneTask), ReminderTask: zeroIfNil(row.ReminderTask),
			SourceMessageID: zeroIfNil(row.SourceMessageID), Handover: row.Handover, CreatedAt: row.CreatedAt.Time,
		})
	}
	return items, nil
}

// DropPM implements studio.Repository.
func (repository *StudioRepository) DropPM(ctx context.Context, id int64) error {
	if err := repository.db.WithContext(ctx).Exec(`DELETE FROM studio_pm_queue WHERE id = ?`, id).Error; err != nil {
		return fmt.Errorf("forget the PM prompt %d: %w", id, err)
	}
	return nil
}

// PMWaiting implements studio.Repository.
func (repository *StudioRepository) PMWaiting(ctx context.Context) (map[int64]int, error) {
	var rows []struct {
		StudioID int64
		Count    int
	}
	if err := repository.db.WithContext(ctx).Raw(`SELECT studio_id, COUNT(*) AS count FROM studio_pm_queue GROUP BY studio_id`).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("count the prompts that wait for the PMs: %w", err)
	}
	waiting := make(map[int64]int, len(rows))
	for _, row := range rows {
		waiting[row.StudioID] = row.Count
	}
	return waiting, nil
}

// OwnerMessages implements studio.Repository.
func (repository *StudioRepository) OwnerMessages(ctx context.Context, studioID int64, ids []int64) ([]studio.Message, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []studioMessageRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT `+messageColumns+` FROM studio_messages WHERE studio_id = ? AND role = 'owner' AND id IN ? ORDER BY id`,
		studioID, ids).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the owner messages of studio %d: %w", studioID, err)
	}
	messages := make([]studio.Message, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, row.message())
	}
	return messages, nil
}

// HasHandover implements studio.Repository.
func (repository *StudioRepository) HasHandover(ctx context.Context, studioID, messageID int64) (bool, error) {
	var count int64
	if err := repository.db.WithContext(ctx).Raw(`SELECT COUNT(*) FROM studio_messages WHERE id = ? AND studio_id = ? AND role = 'coordinator'`,
		messageID, studioID).Scan(&count).Error; err != nil {
		return false, fmt.Errorf("look for handover %d of studio %d: %w", messageID, studioID, err)
	}
	return count > 0, nil
}

// AppendLog implements studio.Repository.
func (repository *StudioRepository) AppendLog(ctx context.Context, entry studio.LogEntry) (studio.LogEntry, error) {
	stored, err := repository.AppendLogs(ctx, []studio.LogEntry{entry})
	if err != nil || len(stored) == 0 {
		entry.Body = studio.CutLog(entry.Body)
		return entry, err
	}
	return stored[0], nil
}

// AppendLogs implements studio.Repository.
func (repository *StudioRepository) AppendLogs(ctx context.Context, entries []studio.LogEntry) ([]studio.LogEntry, error) {
	kept := make([]studio.LogEntry, 0, len(entries))
	for _, entry := range entries {
		entry.Body = studio.CutLog(entry.Body)
		if entry.Body == "" {
			continue
		}
		if entry.Kind != studio.LogText && entry.Kind != studio.LogTool && entry.Kind != studio.LogOwner {
			return nil, fmt.Errorf("store a studio log line: unknown kind %q", entry.Kind)
		}
		kept = append(kept, entry)
	}
	if len(kept) == 0 {
		return kept, nil
	}
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tasks []int64
		for index := range kept {
			entry := &kept[index]
			var inserted []struct {
				ID     int64
				TaskID int64
			}
			if err := tx.Raw(`INSERT INTO studio_logs (session_id, task_id, kind, body, created_at)
				SELECT id, task_id, ?, ?, ? FROM studio_sessions WHERE id = ? AND task_id IS NOT NULL RETURNING id, task_id`,
				string(entry.Kind), entry.Body, stamp(entry.CreatedAt), entry.SessionID).Scan(&inserted).Error; err != nil {
				return fmt.Errorf("store a studio log line: %w", err)
			}
			if len(inserted) != 1 {
				return fmt.Errorf("store a studio log line of session %d: %w", entry.SessionID, studio.ErrNotFound)
			}
			entry.ID = inserted[0].ID
			if !slices.Contains(tasks, inserted[0].TaskID) {
				tasks = append(tasks, inserted[0].TaskID)
			}
		}
		for _, taskID := range tasks {
			if err := tx.Exec(`DELETE FROM studio_logs WHERE task_id = ? AND id <= (SELECT id FROM studio_logs WHERE task_id = ? ORDER BY id DESC LIMIT 1 OFFSET ?)`,
				taskID, taskID, studio.MaxLogLines).Error; err != nil {
				return fmt.Errorf("drop the oldest output of studio task %d: %w", taskID, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return kept, nil
}

// Logs implements studio.Repository.
func (repository *StudioRepository) Logs(ctx context.Context, taskID, afterID int64, limit int) ([]studio.LogEntry, error) {
	var rows []studioLogRow
	if err := repository.db.WithContext(ctx).Raw(`SELECT l.id, l.session_id, l.kind, l.body, l.created_at, coalesce(p.role = 'worker', 0) AS sub
		FROM studio_logs l JOIN studio_sessions s ON s.id = l.session_id LEFT JOIN studio_sessions p ON p.id = s.parent_id
		WHERE l.task_id = ? AND l.id > ? ORDER BY l.id LIMIT ?`, taskID, afterID, limit).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("read the log of studio task %d: %w", taskID, err)
	}
	entries := make([]studio.LogEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, studio.LogEntry{ID: row.ID, SessionID: row.SessionID, Kind: studio.LogKind(row.Kind), Body: row.Body, Sub: row.Sub, CreatedAt: row.CreatedAt.Time})
	}
	return entries, nil
}

// InterruptRunning implements studio.Repository.
func (repository *StudioRepository) InterruptRunning(ctx context.Context, now time.Time) (studio.Interrupted, error) {
	var interrupted studio.Interrupted
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var running []struct {
			ID       int64
			StudioID int64
			TaskID   *int64
		}
		if err := tx.Raw(`SELECT id, studio_id, task_id FROM studio_sessions WHERE ended_at IS NULL ORDER BY id`).Scan(&running).Error; err != nil {
			return fmt.Errorf("read the running studio sessions: %w", err)
		}
		for _, row := range running {
			if _, err := insertEvent(tx, studio.Event{StudioID: row.StudioID, SessionID: row.ID, TaskID: row.TaskID, Kind: studio.EventInterrupted, Summary: "程式重啟", CreatedAt: now}); err != nil {
				return err
			}
			if err := tx.Exec(`UPDATE studio_sessions SET status = 'failed', ended_at = ? WHERE id = ? AND ended_at IS NULL`, stamp(now), row.ID).Error; err != nil {
				return fmt.Errorf("end studio session %d: %w", row.ID, err)
			}
		}
		interrupted.Sessions = len(running)
		var open []studioTaskRow
		if err := tx.Raw(`SELECT ` + taskColumns + ` FROM studio_tasks WHERE status IN ('running','needs_you') ORDER BY id`).Scan(&open).Error; err != nil {
			return fmt.Errorf("read the open studio tasks: %w", err)
		}
		byStudio := map[int64][]studio.Task{}
		var studios []int64
		hadSession := map[int64]bool{}
		for _, row := range running {
			if row.TaskID != nil {
				hadSession[*row.TaskID] = true
			}
		}
		for _, row := range open {
			task := row.task()
			// a resumed task that waits for the owner has no worker to interrupt, and a task whose worker has ended
			// still waits for the PM's report
			if !hadSession[task.ID] {
				if task.Status == studio.TaskRunning && task.ResultEventID == nil {
					interrupted.AwaitingReport = append(interrupted.AwaitingReport, task)
				}
				continue
			}
			if _, err := endTask(tx, task.ID, studio.TaskFailed, now); err != nil {
				return err
			}
			if _, err := insertEvent(tx, studio.Event{StudioID: task.StudioID, TaskID: &task.ID, Kind: studio.EventFailed, Summary: "程式重啟", CreatedAt: now}); err != nil {
				return err
			}
			task.Status = studio.TaskFailed
			interrupted.Tasks = append(interrupted.Tasks, task)
			if _, seen := byStudio[task.StudioID]; !seen {
				studios = append(studios, task.StudioID)
			}
			byStudio[task.StudioID] = append(byStudio[task.StudioID], task)
		}
		slices.Sort(studios)
		for _, studioID := range studios {
			tasks := byStudio[studioID]
			titles := make([]string, 0, len(tasks))
			for _, task := range tasks {
				titles = append(titles, "「"+task.Title+"」")
			}
			line := fmt.Sprintf("程式重啟，%d 件進行中的任務中斷了：%s", len(tasks), strings.Join(titles, "、"))
			if _, err := insertEvent(tx, studio.Event{StudioID: studioID, TaskID: &tasks[0].ID, Kind: studio.EventInterrupted, Summary: cutSummary(line, "程式重啟"), Notify: true, CreatedAt: now}); err != nil {
				return err
			}
			if utf8.RuneCountInString(line) > studio.MaxMessageChars {
				line = string([]rune(line)[:studio.MaxMessageChars])
			}
			if err := tx.Exec(`INSERT INTO studio_messages (studio_id, role, body, task_ids_json, said_at, created_at) VALUES (?, 'system', ?, '[]', ?, ?)`, studioID, line, stamp(now), stamp(now)).Error; err != nil {
				return fmt.Errorf("store the restart line of studio %d: %w", studioID, err)
			}
		}
		return nil
	})
	if err != nil {
		return studio.Interrupted{}, err
	}
	return interrupted, nil
}

// Prune implements studio.Repository.
func (repository *StudioRepository) Prune(ctx context.Context, logsBefore, before time.Time) (studio.Pruned, error) {
	var pruned studio.Pruned
	cutoff := stamp(before)
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		deleted := func(target *int64, what, statement string, arguments ...any) error {
			result := tx.Exec(statement, arguments...)
			if result.Error != nil {
				return fmt.Errorf("prune %s: %w", what, result.Error)
			}
			*target += result.RowsAffected
			return nil
		}
		ended := `SELECT id FROM studio_tasks WHERE ended_at < ? AND NOT ` + reviewing + `
			AND NOT EXISTS (SELECT 1 FROM studio_sessions s WHERE s.task_id = studio_tasks.id AND s.ended_at IS NULL)`
		steps := []error{
			deleted(&pruned.Logs, "studio logs", `DELETE FROM studio_logs WHERE created_at < ?`, stamp(logsBefore)),
			deleted(&pruned.Events, "studio events", `DELETE FROM studio_events WHERE created_at < ?
				AND NOT (kind = 'asked' AND EXISTS (SELECT 1 FROM studio_tasks t WHERE t.id = studio_events.task_id AND t.status = 'needs_you'))`, cutoff),
			deleted(&pruned.Messages, "studio messages", `DELETE FROM studio_messages WHERE created_at < ?`, cutoff),
		}
		if err := errors.Join(steps...); err != nil {
			return err
		}
		sessions, err := deleteTaskSessions(tx, ended, cutoff)
		if err != nil {
			return err
		}
		pruned.Sessions += sessions
		if err := deleted(&pruned.Tasks, "studio tasks", `DELETE FROM studio_tasks WHERE id IN (`+ended+`)
			AND NOT EXISTS (SELECT 1 FROM studio_sessions s WHERE s.task_id = studio_tasks.id)`, cutoff); err != nil {
			return err
		}
		return errors.Join(
			deleted(&pruned.Sessions, "studio workers", `DELETE FROM studio_sessions WHERE role = 'worker' AND task_id IS NULL AND ended_at < ?`, cutoff),
			deleted(&pruned.Sessions, "studio PMs", `DELETE FROM studio_sessions WHERE role = 'window' AND ended_at < ?
				AND NOT EXISTS (SELECT 1 FROM studio_sessions child WHERE child.parent_id = studio_sessions.id)`, cutoff),
		)
	})
	if err != nil {
		return studio.Pruned{}, err
	}
	return pruned, nil
}
