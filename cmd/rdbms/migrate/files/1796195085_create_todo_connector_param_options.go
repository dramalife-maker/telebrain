package files

import (
	"fmt"

	"gorm.io/gorm"
)

// Migrate1796195085 of the cached choices of connector parameters
type Migrate1796195085 struct {
}

// GetDescription of Migrate
func (*Migrate1796195085) GetDescription() string {
	return "連接器參數選項快取：todo_connector_param_option_fetches（抓取狀態）與 todo_connector_param_options（選項）"
}

// paramOptionTables are the two tables of the cache; options reference their fetch row, which references the connector,
// so deleting either cascades down.
var paramOptionTables = []string{
	`CREATE TABLE IF NOT EXISTS todo_connector_param_option_fetches (
	connector_id INTEGER NOT NULL REFERENCES todo_connectors(id) ON DELETE CASCADE,
	param_name   TEXT    NOT NULL,
	source_hash  TEXT    NOT NULL,
	attempted_at TEXT    NOT NULL CHECK (attempted_at GLOB ` + instantFormat + `),
	fetched_at   TEXT    CHECK (fetched_at IS NULL OR fetched_at GLOB ` + instantFormat + `),
	last_error   TEXT,
	PRIMARY KEY (connector_id, param_name)
) WITHOUT ROWID`,
	`CREATE TABLE IF NOT EXISTS todo_connector_param_options (
	connector_id INTEGER NOT NULL,
	param_name   TEXT    NOT NULL,
	value        TEXT    NOT NULL CHECK (length(value) BETWEEN 1 AND 500),
	label        TEXT    NOT NULL CHECK (length(label) BETWEEN 1 AND 100),
	sort_order   INTEGER NOT NULL,
	PRIMARY KEY (connector_id, param_name, value),
	FOREIGN KEY (connector_id, param_name)
		REFERENCES todo_connector_param_option_fetches (connector_id, param_name) ON DELETE CASCADE
) WITHOUT ROWID`,
}

// Up creates the two tables unless they exist.
func (*Migrate1796195085) Up(db *gorm.DB) error {
	for _, statement := range paramOptionTables {
		if err := db.Exec(statement).Error; err != nil {
			return fmt.Errorf("create the parameter option tables: %w", err)
		}
	}
	return nil
}
