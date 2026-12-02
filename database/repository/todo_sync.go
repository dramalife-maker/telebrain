package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"telebrain/database/models"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"

	"gorm.io/gorm"
)

// SyncRepository stores the todo connectors, the sync settings, the links and the runs of todo sync.
type SyncRepository struct {
	db *gorm.DB
}

var (
	_ todosync.ConnectorStore = (*SyncRepository)(nil)
	_ todosync.SettingsStore  = (*SyncRepository)(nil)
	_ todosync.LinkStore      = (*SyncRepository)(nil)
)

// NewSyncRepository creates the repository on db.
func NewSyncRepository(db *gorm.DB) *SyncRepository { return &SyncRepository{db: db} }

// jsonText is the compact JSON of value with sorted keys and without HTML escaping.
func jsonText(value any) (string, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buffer.String(), "\n"), nil
}

// decodeJSON decodes text, keeping numbers as written.
func decodeJSON(text string, target any) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	return decoder.Decode(target)
}

func connectorFromRecord(record models.TodoConnectorRecord) (todosync.Connector, error) {
	connector := todosync.Connector{
		ID: record.ID, Name: record.Name, Enabled: record.Enabled, URL: record.URL, Token: record.Token,
		CreateTool: record.CreateTool, IDPath: record.IDPath, UpdateTool: record.UpdateTool,
	}
	if err := decodeJSON(record.CreateArgs, &connector.CreateArgs); err != nil {
		return todosync.Connector{}, fmt.Errorf("新增參數範本無法解析：%w", err)
	}
	if record.UpdateArgs != nil {
		if err := decodeJSON(*record.UpdateArgs, &connector.UpdateArgs); err != nil {
			return todosync.Connector{}, fmt.Errorf("更新參數範本無法解析：%w", err)
		}
	}
	var statuses any
	if err := decodeJSON(record.StatusMap, &statuses); err != nil {
		return todosync.Connector{}, fmt.Errorf("狀態對應無法解析：%w", err)
	}
	parsed, err := todosync.ParseStatusMap(statuses)
	if err != nil {
		return todosync.Connector{}, err
	}
	connector.Statuses = parsed
	if err := json.Unmarshal([]byte(record.Params), &connector.Params); err != nil {
		return todosync.Connector{}, fmt.Errorf("參數定義無法解析：%w", err)
	}
	if connector.Params == nil {
		connector.Params = []todosync.Param{}
	}
	return connector, nil
}

func recordFromConnector(connector todosync.Connector) (models.TodoConnectorRecord, error) {
	createArgs, err := jsonText(connector.CreateArgs)
	if err != nil {
		return models.TodoConnectorRecord{}, err
	}
	statusMap, err := jsonText(connector.Statuses.JSON())
	if err != nil {
		return models.TodoConnectorRecord{}, err
	}
	params := connector.Params
	if params == nil {
		params = []todosync.Param{}
	}
	paramsText, err := jsonText(params)
	if err != nil {
		return models.TodoConnectorRecord{}, err
	}
	record := models.TodoConnectorRecord{
		ID: connector.ID, Name: connector.Name, Enabled: connector.Enabled, URL: connector.URL, Token: connector.Token,
		CreateTool: connector.CreateTool, CreateArgs: createArgs, IDPath: connector.IDPath, UpdateTool: connector.UpdateTool,
		StatusMap: statusMap, Params: paramsText,
	}
	if connector.UpdateArgs != nil {
		updateArgs, err := jsonText(connector.UpdateArgs)
		if err != nil {
			return models.TodoConnectorRecord{}, err
		}
		record.UpdateArgs = &updateArgs
	}
	return record, nil
}

// List implements todosync.ConnectorStore.
func (repository *SyncRepository) List(ctx context.Context) ([]todosync.Connector, error) {
	var records []models.TodoConnectorRecord
	if err := repository.db.WithContext(ctx).Order("id").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("list connectors: %w", err)
	}
	connectors := make([]todosync.Connector, 0, len(records))
	for _, record := range records {
		connector, err := connectorFromRecord(record)
		if err != nil {
			return nil, fmt.Errorf("connector %d: %w", record.ID, err)
		}
		connectors = append(connectors, connector)
	}
	return connectors, nil
}

// Get implements todosync.ConnectorStore.
func (repository *SyncRepository) Get(ctx context.Context, id int64) (todosync.Connector, error) {
	var records []models.TodoConnectorRecord
	if err := repository.db.WithContext(ctx).Where("id = ?", id).Limit(1).Find(&records).Error; err != nil {
		return todosync.Connector{}, fmt.Errorf("read connector %d: %w", id, err)
	}
	if len(records) == 0 {
		return todosync.Connector{}, todosync.ErrNotFound
	}
	return connectorFromRecord(records[0])
}

const duplicateConnectorName = "已有同名的連接器"

func translateConnectorWrite(err error) error {
	if strings.Contains(err.Error(), uniqueViolationText) {
		return &todosync.InvalidError{Message: duplicateConnectorName}
	}
	return err
}

// Add implements todosync.ConnectorStore.
func (repository *SyncRepository) Add(ctx context.Context, connector todosync.Connector) (int64, error) {
	record, err := recordFromConnector(connector)
	if err != nil {
		return 0, fmt.Errorf("encode connector: %w", err)
	}
	record.ID = 0
	if err := repository.db.WithContext(ctx).Create(&record).Error; err != nil {
		return 0, fmt.Errorf("insert connector: %w", translateConnectorWrite(err))
	}
	return record.ID, nil
}

// Replace implements todosync.ConnectorStore.
func (repository *SyncRepository) Replace(ctx context.Context, id int64, connector todosync.Connector) error {
	record, err := recordFromConnector(connector)
	if err != nil {
		return fmt.Errorf("encode connector: %w", err)
	}
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.TodoConnectorRecord{}).Where("id = ?", id).Select("*").Omit("id").Updates(&record)
		if result.Error != nil {
			return fmt.Errorf("update connector %d: %w", id, translateConnectorWrite(result.Error))
		}
		if result.RowsAffected == 0 {
			return todosync.ErrNotFound
		}
		return pruneOptionFetches(tx, id, record.Params)
	})
}

// Delete implements todosync.ConnectorStore; the foreign keys clear the types and the default connector and delete the
// links and the run.
func (repository *SyncRepository) Delete(ctx context.Context, id int64) error {
	result := repository.db.WithContext(ctx).Delete(&models.TodoConnectorRecord{}, id)
	if result.Error != nil {
		return fmt.Errorf("delete connector %d: %w", id, result.Error)
	}
	if result.RowsAffected == 0 {
		return todosync.ErrNotFound
	}
	return nil
}

type settingsRow struct {
	IntervalHours      int64
	DefaultConnectorID *int64
}

// Settings implements todosync.SettingsStore.
func (repository *SyncRepository) Settings(ctx context.Context) (todosync.Settings, error) {
	var rows []settingsRow
	if err := repository.db.WithContext(ctx).Raw("SELECT interval_hours, default_connector_id FROM todo_sync_settings WHERE id = 1").Scan(&rows).Error; err != nil {
		return todosync.Settings{}, fmt.Errorf("read todo sync settings: %w", err)
	}
	if len(rows) == 0 {
		return todosync.Settings{IntervalHours: todosync.DefaultIntervalHours}, nil
	}
	return todosync.Settings{IntervalHours: rows[0].IntervalHours, DefaultConnectorID: rows[0].DefaultConnectorID}, nil
}

// SaveSettings implements todosync.SettingsStore.
func (repository *SyncRepository) SaveSettings(ctx context.Context, settings todosync.Settings) error {
	err := repository.db.WithContext(ctx).Exec(`INSERT INTO todo_sync_settings (id, interval_hours, default_connector_id) VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET interval_hours = excluded.interval_hours, default_connector_id = excluded.default_connector_id`,
		settings.IntervalHours, settings.DefaultConnectorID).Error
	if err != nil {
		if translateForeignKey(err, todosync.ErrReferenceGone) == todosync.ErrReferenceGone {
			return &todosync.InvalidError{Message: todosync.ErrNotFound.Error()}
		}
		return fmt.Errorf("save todo sync settings: %w", err)
	}
	return nil
}

// Links implements todosync.LinkStore.
func (repository *SyncRepository) Links(ctx context.Context) (map[todosync.LinkKey]todosync.Link, error) {
	var rows []models.TodoSyncLink
	if err := repository.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list todo sync links: %w", err)
	}
	links := make(map[todosync.LinkKey]todosync.Link, len(rows))
	for _, row := range rows {
		links[todosync.LinkKey{TodoID: row.TodoID, ConnectorID: row.ConnectorID}] = todosync.Link{
			ExternalID: row.ExternalID, ArgsHash: row.ArgsHash, Active: row.Active, LastError: row.LastError,
		}
	}
	return links, nil
}

// pendingSelect lists the todos that have a target connector or an active link, with their type name.
const pendingSelect = todoSelect + `LEFT JOIN todo_sync_settings s ON s.id = 1
	WHERE (t.status IN ('open', 'doing')
		AND CASE WHEN t.type_id IS NULL THEN s.default_connector_id ELSE y.connector_id END IS NOT NULL)
		OR EXISTS (SELECT 1 FROM todo_sync_links l WHERE l.todo_id = t.id AND l.active = 1)
	ORDER BY t.id`

// PendingTodos implements todosync.LinkStore.
func (repository *SyncRepository) PendingTodos(ctx context.Context) ([]todo.Todo, error) {
	var rows []todoRow
	if err := repository.db.WithContext(ctx).Raw(pendingSelect).Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("list the todos to sync: %w", err)
	}
	todos := make([]todo.Todo, 0, len(rows))
	for _, row := range rows {
		todos = append(todos, row.toDomain())
	}
	return todos, nil
}

func (repository *SyncRepository) exec(ctx context.Context, action, statement string, arguments ...any) (int64, error) {
	result := repository.db.WithContext(ctx).Exec(statement, arguments...)
	if result.Error != nil {
		return 0, fmt.Errorf("%s: %w", action, translateForeignKey(result.Error, todosync.ErrReferenceGone))
	}
	return result.RowsAffected, nil
}

// Hold implements todosync.LinkStore.
func (repository *SyncRepository) Hold(ctx context.Context, todoID, connectorID int64, message string) error {
	_, err := repository.exec(ctx, "hold the push", `INSERT INTO todo_sync_links (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error)
		VALUES (?, ?, NULL, '', NULL, 0, ?) ON CONFLICT(todo_id, connector_id) DO UPDATE SET last_error = excluded.last_error`, todoID, connectorID, message)
	return err
}

// FailCreate implements todosync.LinkStore.
func (repository *SyncRepository) FailCreate(ctx context.Context, todoID, connectorID int64, message string) error {
	_, err := repository.exec(ctx, "record the failed create", `INSERT INTO todo_sync_links (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error)
		VALUES (?, ?, NULL, '', NULL, 0, ?) ON CONFLICT(todo_id, connector_id) DO UPDATE SET active = 0, last_error = excluded.last_error`, todoID, connectorID, message)
	return err
}

// Activate implements todosync.LinkStore.
func (repository *SyncRepository) Activate(ctx context.Context, todoID, connectorID int64, externalID, hash string, at time.Time) error {
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("UPDATE todo_sync_links SET active = 0 WHERE todo_id = ? AND connector_id != ? AND active = 1", todoID, connectorID).Error; err != nil {
			return err
		}
		return tx.Exec(`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error)
			VALUES (?, ?, ?, ?, ?, 1, NULL) ON CONFLICT(todo_id, connector_id) DO UPDATE SET
			external_id = excluded.external_id, args_hash = excluded.args_hash, last_push_at = excluded.last_push_at, active = 1, last_error = NULL`,
			todoID, connectorID, externalID, hash, models.Time{Time: at}).Error
	})
	if err != nil {
		return fmt.Errorf("store the created link: %w", translateForeignKey(err, todosync.ErrReferenceGone))
	}
	return nil
}

// RecordUpdate implements todosync.LinkStore.
func (repository *SyncRepository) RecordUpdate(ctx context.Context, todoID, connectorID int64, externalID, hash string, at time.Time) (bool, error) {
	changed, err := repository.exec(ctx, "store the updated link", `UPDATE todo_sync_links SET args_hash = ?, last_push_at = ?, last_error = NULL
		WHERE todo_id = ? AND connector_id = ? AND active = 1 AND external_id = ?`, hash, models.Time{Time: at}, todoID, connectorID, externalID)
	return changed > 0, err
}

// FailUpdate implements todosync.LinkStore.
func (repository *SyncRepository) FailUpdate(ctx context.Context, todoID, connectorID int64, externalID, message string) (bool, error) {
	changed, err := repository.exec(ctx, "record the failed update", `UPDATE todo_sync_links SET last_error = ?
		WHERE todo_id = ? AND connector_id = ? AND active = 1 AND external_id = ?`, message, todoID, connectorID, externalID)
	return changed > 0, err
}

// Deactivate implements todosync.LinkStore.
func (repository *SyncRepository) Deactivate(ctx context.Context, todoID, connectorID int64) error {
	_, err := repository.exec(ctx, "deactivate the link", "UPDATE todo_sync_links SET active = 0 WHERE todo_id = ? AND connector_id = ? AND active = 1", todoID, connectorID)
	return err
}

// SaveRun implements todosync.LinkStore.
func (repository *SyncRepository) SaveRun(ctx context.Context, run todosync.Run) error {
	_, err := repository.exec(ctx, "save the sync run", `INSERT INTO todo_sync_runs (connector_id, started_at, ended_at, successes, failures, last_error)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(connector_id) DO UPDATE SET started_at = excluded.started_at, ended_at = excluded.ended_at,
		successes = excluded.successes, failures = excluded.failures, last_error = excluded.last_error`,
		run.ConnectorID, models.Time{Time: run.StartedAt}, models.Time{Time: run.EndedAt}, run.Successes, run.Failures, run.LastError)
	return err
}

// Runs implements todosync.LinkStore.
func (repository *SyncRepository) Runs(ctx context.Context) (map[int64]todosync.Run, error) {
	var rows []models.TodoSyncRun
	if err := repository.db.WithContext(ctx).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list todo sync runs: %w", err)
	}
	runs := make(map[int64]todosync.Run, len(rows))
	for _, row := range rows {
		run := todosync.Run{ConnectorID: row.ConnectorID, Successes: row.Successes, Failures: row.Failures, LastError: row.LastError}
		if row.StartedAt != nil {
			run.StartedAt = row.StartedAt.Time
		}
		if row.EndedAt != nil {
			run.EndedAt = row.EndedAt.Time
		}
		runs[row.ConnectorID] = run
	}
	return runs, nil
}

// HeldMessages implements todosync.LinkStore.
func (repository *SyncRepository) HeldMessages(ctx context.Context) (map[int64][]string, error) {
	var rows []struct {
		ConnectorID int64
		LastError   string
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT l.connector_id, l.last_error FROM todo_sync_links l
		JOIN todos t ON t.id = l.todo_id
		WHERE l.last_error LIKE ? AND t.status IN (?, ?) ORDER BY l.connector_id, l.todo_id`,
		todosync.MissingParamsPrefix+"%", todo.StatusOpen, todo.StatusDoing).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("read the links held for missing parameters: %w", err)
	}
	held := map[int64][]string{}
	for _, row := range rows {
		held[row.ConnectorID] = append(held[row.ConnectorID], row.LastError)
	}
	return held, nil
}

// Pending implements todosync.LinkStore.
func (repository *SyncRepository) Pending(ctx context.Context) (map[int64]int64, error) {
	var rows []struct {
		ConnectorID int64
		Pending     int64
	}
	err := repository.db.WithContext(ctx).Raw(`SELECT connector_id, COUNT(*) AS pending FROM todo_sync_links
		WHERE last_error IS NOT NULL AND (active = 1 OR (active = 0 AND external_id IS NULL)) GROUP BY connector_id`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("count the pending links: %w", err)
	}
	pending := make(map[int64]int64, len(rows))
	for _, row := range rows {
		pending[row.ConnectorID] = row.Pending
	}
	return pending, nil
}
