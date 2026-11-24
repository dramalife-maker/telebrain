package files

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795298524 of the constraints todo sync relies on
type Migrate1795298524 struct {
}

// TableName of Migrate
func (*Migrate1795298524) TableName() string { return "todo_sync_links" }

// GetDescription of Migrate
func (*Migrate1795298524) GetDescription() string {
	return "待辦同步約束：active 連結必須有 external_id、connector params 必須是陣列"
}

// paramsArrayTriggers keep todo_connectors.params a JSON array. todo_connectors is referenced by other tables, so
// it cannot be rebuilt to take a CHECK; a trigger refuses the same writes.
var paramsArrayTriggers = []string{
	`CREATE TRIGGER todo_connectors_params_array_insert BEFORE INSERT ON todo_connectors
		WHEN json_type(NEW.params) IS NOT 'array'
		BEGIN SELECT RAISE(ABORT, 'CHECK constraint failed: todo_connectors.params must be a JSON array'); END`,
	`CREATE TRIGGER todo_connectors_params_array_update BEFORE UPDATE OF params ON todo_connectors
		WHEN json_type(NEW.params) IS NOT 'array'
		BEGIN SELECT RAISE(ABORT, 'CHECK constraint failed: todo_connectors.params must be a JSON array'); END`,
}

func todoSyncLinksRebuild() tableRebuild {
	return tableRebuild{
		table: "todo_sync_links",
		create: `CREATE TABLE todo_sync_links (
			todo_id      INTEGER NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
			connector_id INTEGER NOT NULL REFERENCES todo_connectors(id) ON DELETE CASCADE,
			external_id  TEXT,
			args_hash    TEXT    NOT NULL DEFAULT '',
			last_push_at TEXT    ` + instantCheck("last_push_at") + `,
			active       INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0, 1)),
			last_error   TEXT,
			PRIMARY KEY (todo_id, connector_id),
			CHECK (active = 0 OR (external_id IS NOT NULL AND external_id <> ''))
		)`,
		columns: []string{"todo_id", "connector_id", "external_id", "args_hash", "last_push_at", "active", "last_error"},
		selects: []string{"todo_id", "connector_id", blankToNull("external_id"), "args_hash", "last_push_at",
			"CASE WHEN active != 0 AND external_id IS NOT NULL AND trim(external_id) != '' THEN 1 ELSE 0 END", "last_error"},
		after: []string{
			"CREATE UNIQUE INDEX todo_sync_links_one_active ON todo_sync_links (todo_id) WHERE active = 1",
			"CREATE INDEX idx_todo_sync_links_connector ON todo_sync_links (connector_id)",
		},
	}
}

// Up rebuilds todo_sync_links so that an active link must have an external id (an active link without one becomes
// inactive, a blank external id becomes NULL) and adds the triggers that keep the params of a connector a JSON
// array. Connectors whose params are not an array are listed first and stop the migration before anything changes.
// A database that already has the triggers is left alone, so it is safe to run repeatedly.
func (*Migrate1795298524) Up(db *gorm.DB) error {
	var triggers []string
	if err := db.Raw("SELECT name FROM sqlite_master WHERE type = 'trigger' AND name = 'todo_connectors_params_array_insert'").Scan(&triggers).Error; err != nil {
		return fmt.Errorf("look for the connector triggers: %w", err)
	}
	if len(triggers) > 0 {
		return nil
	}
	var ids []string
	if err := db.Raw(fmt.Sprintf("SELECT CAST(id AS TEXT) FROM todo_connectors WHERE json_type(params) IS NOT 'array' ORDER BY id LIMIT %d", maxListedRows)).Scan(&ids).Error; err != nil {
		return fmt.Errorf("check todo_connectors.params: %w", err)
	}
	if len(ids) > 0 {
		return fmt.Errorf("the todo sync tables cannot be migrated: todo_connectors: params of row %s is not a JSON array", strings.Join(ids, ", "))
	}
	if err := rebuildTable(db, todoSyncLinksRebuild()); err != nil {
		return err
	}
	for _, statement := range paramsArrayTriggers {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("create the connector params trigger: %w", err)
		}
	}
	return nil
}
