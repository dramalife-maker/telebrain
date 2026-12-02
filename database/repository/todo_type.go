package repository

import (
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

// uniqueViolationText is what SQLite reports for a UNIQUE constraint violation.
const uniqueViolationText = "UNIQUE constraint failed"

// TodoTypeRepository stores todo types in the todo_types table.
type TodoTypeRepository struct {
	db *gorm.DB
}

var _ todo.TypeRepository = (*TodoTypeRepository)(nil)

// NewTodoTypeRepository creates the repository on db.
func NewTodoTypeRepository(db *gorm.DB) *TodoTypeRepository {
	return &TodoTypeRepository{db: db}
}

type typeRow struct {
	ID            int64
	Name          string
	SortOrder     int64
	ConnectorID   *int64
	AIInstruction string `gorm:"column:ai_instruction"`
	TodoCount     int64
}

// List returns the types ordered by sort order then id.
func (repository *TodoTypeRepository) List(ctx context.Context) ([]todo.Type, error) {
	var rows []typeRow
	err := repository.db.WithContext(ctx).Raw(`SELECT y.id, y.name, y.sort_order, y.connector_id, y.ai_instruction,
		(SELECT COUNT(*) FROM todos t WHERE t.type_id = y.id) AS todo_count
		FROM todo_types y ORDER BY y.sort_order, y.id`).Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list todo types: %w", err)
	}
	types := make([]todo.Type, 0, len(rows))
	for _, row := range rows {
		types = append(types, todo.Type{
			ID: row.ID, Name: row.Name, SortOrder: row.SortOrder, TodoCount: row.TodoCount,
			ConnectorID: row.ConnectorID, AIInstruction: row.AIInstruction,
		})
	}
	return types, nil
}

// Add appends a type after the last one and returns its id; a name already in use is todo.ErrTypeDuplicate.
func (repository *TodoTypeRepository) Add(ctx context.Context, name string) (int64, error) {
	var id int64
	err := repository.db.WithContext(ctx).Raw(`INSERT INTO todo_types (name, sort_order)
		VALUES (?, (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM todo_types)) RETURNING id`, name).Scan(&id).Error
	if err != nil {
		return 0, translateTypeWriteError(err)
	}
	return id, nil
}

// SetInstruction stores the instruction, or returns todo.ErrTypeNotFound.
func (repository *TodoTypeRepository) SetInstruction(ctx context.Context, id int64, instruction string) error {
	result := repository.db.WithContext(ctx).Model(&models.TodoType{}).Where("id = ?", id).Update("ai_instruction", instruction)
	if result.Error != nil {
		return fmt.Errorf("set todo type %d instruction: %w", id, result.Error)
	}
	if result.RowsAffected == 0 {
		return todo.ErrTypeNotFound
	}
	return nil
}

// Update applies the changes in one transaction.
func (repository *TodoTypeRepository) Update(ctx context.Context, id int64, update todo.TypeUpdate) error {
	return repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRow(tx, "todo_types", id, todo.ErrTypeNotFound); err != nil {
			return err
		}
		if update.Name != nil {
			if err := tx.Model(&models.TodoType{}).Where("id = ?", id).Update("name", *update.Name).Error; err != nil {
				return translateTypeWriteError(err)
			}
		}
		if update.SortOrder != nil {
			if err := tx.Model(&models.TodoType{}).Where("id = ?", id).Update("sort_order", *update.SortOrder).Error; err != nil {
				return fmt.Errorf("set todo type %d sort order: %w", id, err)
			}
		}
		if update.ConnectorID.Set {
			if update.ConnectorID.Value != nil {
				if err := requireRow(tx, "todo_connectors", *update.ConnectorID.Value, todo.ErrUnknownConnector); err != nil {
					return err
				}
			}
			if err := tx.Model(&models.TodoType{}).Where("id = ?", id).Update("connector_id", update.ConnectorID.Value).Error; err != nil {
				return fmt.Errorf("set todo type %d connector: %w", id, translateForeignKey(err, todo.ErrUnknownConnector))
			}
		}
		return nil
	})
}

// Delete removes the type, clears it from todos that use it and returns how many todos were cleared.
func (repository *TodoTypeRepository) Delete(ctx context.Context, id int64, at time.Time) (int64, error) {
	var cleared int64
	err := repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := requireRow(tx, "todo_types", id, todo.ErrTypeNotFound); err != nil {
			return err
		}
		result := tx.Exec("UPDATE todos SET type_id = NULL, updated_at = ? WHERE type_id = ?", models.Time{Time: at}, id)
		if result.Error != nil {
			return fmt.Errorf("clear todo type %d from todos: %w", id, result.Error)
		}
		cleared = result.RowsAffected
		if err := tx.Delete(&models.TodoType{}, id).Error; err != nil {
			return fmt.Errorf("delete todo type %d: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return cleared, nil
}

// requireRow returns missing when the table has no row with id.
func requireRow(tx *gorm.DB, table string, id int64, missing error) error {
	var count int64
	if err := tx.Table(table).Where("id = ?", id).Count(&count).Error; err != nil {
		return fmt.Errorf("check %s %d: %w", table, id, err)
	}
	if count == 0 {
		return missing
	}
	return nil
}

func translateTypeWriteError(err error) error {
	if strings.Contains(err.Error(), uniqueViolationText) {
		return todo.ErrTypeDuplicate
	}
	return fmt.Errorf("write todo type: %w", err)
}

// ConnectorRepository reads the external todo connectors.
type ConnectorRepository struct {
	db *gorm.DB
}

var _ todo.ConnectorReader = (*ConnectorRepository)(nil)

// NewConnectorRepository creates the repository on db.
func NewConnectorRepository(db *gorm.DB) *ConnectorRepository {
	return &ConnectorRepository{db: db}
}

// Catalog returns every connector and the connector used by todos without a type.
func (repository *ConnectorRepository) Catalog(ctx context.Context) (todo.ConnectorCatalog, error) {
	session := repository.db.WithContext(ctx)
	var rows []models.TodoConnector
	if err := session.Order("id").Find(&rows).Error; err != nil {
		return todo.ConnectorCatalog{}, fmt.Errorf("list connectors: %w", err)
	}
	catalog := todo.ConnectorCatalog{Connectors: make([]todo.Connector, 0, len(rows))}
	sourced := make([]int64, 0, len(rows))
	for _, row := range rows {
		var params []todo.ConnectorParam
		if err := json.Unmarshal([]byte(row.Params), &params); err != nil {
			return todo.ConnectorCatalog{}, fmt.Errorf("參數定義無法解析：%w", err)
		}
		var definitions []todosync.Param
		if err := json.Unmarshal([]byte(row.Params), &definitions); err != nil {
			return todo.ConnectorCatalog{}, fmt.Errorf("參數定義無法解析：%w", err)
		}
		if todosync.HasOptionsSource(definitions) {
			sourced = append(sourced, row.ID)
		}
		catalog.Connectors = append(catalog.Connectors, todo.Connector{ID: row.ID, Name: row.Name, Params: params})
	}
	cached, err := loadOptions(ctx, repository.db, sourced)
	if err != nil {
		return todo.ConnectorCatalog{}, err
	}
	for index, connector := range catalog.Connectors {
		for position, param := range connector.Params {
			for _, option := range cached[connector.ID][param.Name].Options {
				catalog.Connectors[index].Params[position].Options = append(catalog.Connectors[index].Params[position].Options, todo.ConnectorOption{Value: option.Value, Label: option.Label})
			}
		}
	}
	var settings []models.TodoSyncSetting
	if err := session.Where("id = ?", 1).Find(&settings).Error; err != nil {
		return todo.ConnectorCatalog{}, fmt.Errorf("read todo sync settings: %w", err)
	}
	if len(settings) > 0 {
		catalog.DefaultConnectorID = settings[0].DefaultConnectorID
	}
	return catalog, nil
}
