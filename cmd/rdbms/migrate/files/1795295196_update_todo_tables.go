package files

import (
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// Migrate1795295196 of the todo tables
type Migrate1795295196 struct {
}

// TableName of Migrate
func (*Migrate1795295196) TableName() string { return "todos" }

// GetDescription of Migrate
func (*Migrate1795295196) GetDescription() string {
	return "待辦資料表重建：外鍵、AUTOINCREMENT、+08:00 時間與 CHECK、索引；memories 預設時間；projects 名稱唯一"
}

// dateOnly is the CHECK pattern of a due or start time that carries no time of day.
const dateOnly = `'[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'`

// utcStart is what a time text must start with to be read as UTC text without an offset.
const utcStart = `'[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]*'`

// minutesFormat and secondsFormat are the Taiwan wall-clock forms (T or space between date and time) the Rust
// implementation may have written to due_at and start_at without an offset.
const (
	minutesFormat = `'[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9][ T][0-9][0-9]:[0-9][0-9]'`
	secondsFormat = `'[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9][ T][0-9][0-9]:[0-9][0-9]:[0-9][0-9]'`
)

func wallClockCheck(column string) string {
	return fmt.Sprintf("CHECK (%[1]s IS NULL OR %[1]s GLOB %[2]s OR %[1]s GLOB %[3]s)", column, dateOnly, instantFormat)
}

func jsonCheck(column string, nullable bool) string {
	if nullable {
		return fmt.Sprintf("CHECK (%[1]s IS NULL OR json_valid(%[1]s))", column)
	}
	return fmt.Sprintf("CHECK (json_valid(%s))", column)
}

// convertible is the condition under which the text of a time column can be converted by toTaiwan.
func convertible(column string) string {
	return fmt.Sprintf("(%[1]s GLOB %[2]s OR (%[1]s NOT LIKE '%%+08:00' AND %[1]s GLOB %[3]s AND strftime('%%Y-%%m-%%d %%H:%%M:%%S', %[1]s) IS NOT NULL))", column, instantFormat, utcStart)
}

// wallClock converts due_at and start_at: a date or a Taiwan wall-clock time becomes text the CHECK accepts, a
// value in no known form becomes NULL (the precheck has refused such rows before).
func wallClock(column string) string {
	return fmt.Sprintf(`CASE WHEN %[1]s IS NULL OR trim(%[1]s) = '' THEN NULL
		WHEN %[1]s GLOB %[2]s OR %[1]s GLOB %[3]s THEN %[1]s
		WHEN %[1]s GLOB %[4]s THEN replace(%[1]s, 'T', ' ') || ':00+08:00'
		WHEN %[1]s GLOB %[5]s THEN replace(%[1]s, 'T', ' ') || '+08:00' END`, column, dateOnly, instantFormat, minutesFormat, secondsFormat)
}

// blankToNull makes a blank optional text NULL.
func blankToNull(column string) string { return fmt.Sprintf("NULLIF(trim(%s), '')", column) }

// asBoolean turns a boolean column into 0 or 1.
func asBoolean(column string) string {
	return fmt.Sprintf("CASE WHEN %s != 0 THEN 1 ELSE 0 END", column)
}

func todoRebuilds() []tableRebuild {
	return []tableRebuild{
		{
			table: "todo_connectors",
			create: `CREATE TABLE todo_connectors (
				id          INTEGER PRIMARY KEY AUTOINCREMENT,
				name        TEXT    NOT NULL UNIQUE,
				enabled     INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
				url         TEXT    NOT NULL,
				token       TEXT    NOT NULL DEFAULT '',
				create_tool TEXT    NOT NULL,
				create_args TEXT    NOT NULL ` + jsonCheck("create_args", false) + `,
				id_path     TEXT    NOT NULL,
				update_tool TEXT,
				update_args TEXT    ` + jsonCheck("update_args", true) + `,
				status_map  TEXT    NOT NULL ` + jsonCheck("status_map", false) + `,
				params      TEXT    NOT NULL DEFAULT '[]' ` + jsonCheck("params", false) + `,
				CHECK ((update_tool IS NULL) = (update_args IS NULL))
			)`,
			columns: []string{"id", "name", "enabled", "url", "token", "create_tool", "create_args", "id_path", "update_tool", "update_args", "status_map", "params"},
			selects: []string{"id", "name", asBoolean("enabled"), "url", "token", "create_tool", "create_args", "id_path", blankToNull("update_tool"), blankToNull("update_args"), "status_map", "params"},
		},
		{
			table: "todo_types",
			create: `CREATE TABLE todo_types (
				id             INTEGER PRIMARY KEY AUTOINCREMENT,
				name           TEXT    NOT NULL UNIQUE,
				sort_order     INTEGER NOT NULL DEFAULT 0,
				ai_instruction TEXT    NOT NULL DEFAULT '',
				connector_id   INTEGER REFERENCES todo_connectors(id) ON DELETE SET NULL
			)`,
			columns: []string{"id", "name", "sort_order", "ai_instruction", "connector_id"},
			selects: []string{"id", "name", "sort_order", "ai_instruction", orNull("connector_id", "todo_connectors")},
		},
		{
			table: "todo_sync_settings",
			create: `CREATE TABLE todo_sync_settings (
				id                   INTEGER PRIMARY KEY CHECK (id = 1),
				interval_hours       INTEGER NOT NULL DEFAULT 3 CHECK (interval_hours BETWEEN 1 AND 24),
				default_connector_id INTEGER REFERENCES todo_connectors(id) ON DELETE SET NULL
			)`,
			columns: []string{"id", "interval_hours", "default_connector_id"},
			selects: []string{"id", "min(max(interval_hours, 1), 24)", orNull("default_connector_id", "todo_connectors")},
		},
		{
			table: "todos",
			create: `CREATE TABLE todos (
				id           INTEGER PRIMARY KEY AUTOINCREMENT,
				title        TEXT    NOT NULL DEFAULT '',
				content      TEXT    NOT NULL,
				status       TEXT    NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'doing', 'done', 'cancelled')),
				due_at       TEXT    ` + wallClockCheck("due_at") + `,
				start_at     TEXT    ` + wallClockCheck("start_at") + `,
				type_id      INTEGER REFERENCES todo_types(id) ON DELETE SET NULL,
				completed_at TEXT    ` + instantCheck("completed_at") + `,
				source_type  TEXT,
				source       TEXT,
				params       TEXT    ` + jsonCheck("params", true) + `,
				created_at   TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (created_at GLOB ` + instantFormat + `),
				updated_at   TEXT    NOT NULL DEFAULT ` + nowTaiwan + ` CHECK (updated_at GLOB ` + instantFormat + `)
			)`,
			columns: []string{"id", "title", "content", "status", "due_at", "start_at", "type_id", "completed_at", "source_type", "source", "params", "created_at", "updated_at"},
			selects: []string{"id", "title", "content", "status", wallClock("due_at"), wallClock("start_at"), orNull("type_id", "todo_types"), toTaiwan("completed_at"), "source_type", "source", blankToNull("params"), toTaiwan("created_at"), toTaiwan("updated_at")},
			after: []string{
				"CREATE INDEX idx_todos_type ON todos (type_id)",
				"CREATE INDEX idx_todos_completed ON todos (completed_at DESC, id DESC) WHERE status = 'done' AND completed_at IS NOT NULL",
			},
		},
		{
			table: "todo_sync_links",
			create: `CREATE TABLE todo_sync_links (
				todo_id      INTEGER NOT NULL REFERENCES todos(id) ON DELETE CASCADE,
				connector_id INTEGER NOT NULL REFERENCES todo_connectors(id) ON DELETE CASCADE,
				external_id  TEXT,
				args_hash    TEXT    NOT NULL DEFAULT '',
				last_push_at TEXT    ` + instantCheck("last_push_at") + `,
				active       INTEGER NOT NULL DEFAULT 0 CHECK (active IN (0, 1)),
				last_error   TEXT,
				PRIMARY KEY (todo_id, connector_id)
			)`,
			columns: []string{"todo_id", "connector_id", "external_id", "args_hash", "last_push_at", "active", "last_error"},
			selects: []string{"todo_id", "connector_id", "external_id", "args_hash", toTaiwan("last_push_at"),
				"CASE WHEN active != 0 AND external_id IS NOT NULL AND trim(external_id) != '' THEN 1 ELSE 0 END", "last_error"},
			where: "todo_id IN (SELECT id FROM todos) AND connector_id IN (SELECT id FROM todo_connectors)",
			after: []string{
				"CREATE UNIQUE INDEX todo_sync_links_one_active ON todo_sync_links (todo_id) WHERE active = 1",
				"CREATE INDEX idx_todo_sync_links_connector ON todo_sync_links (connector_id)",
			},
		},
		{
			table: "todo_sync_runs",
			create: `CREATE TABLE todo_sync_runs (
				connector_id INTEGER PRIMARY KEY REFERENCES todo_connectors(id) ON DELETE CASCADE,
				started_at   TEXT    ` + instantCheck("started_at") + `,
				ended_at     TEXT    ` + instantCheck("ended_at") + `,
				successes    INTEGER NOT NULL DEFAULT 0,
				failures     INTEGER NOT NULL DEFAULT 0,
				last_error   TEXT
			)`,
			columns: []string{"connector_id", "started_at", "ended_at", "successes", "failures", "last_error"},
			selects: []string{"connector_id", toTaiwan("started_at"), toTaiwan("ended_at"), "successes", "failures", "last_error"},
			where:   "connector_id IN (SELECT id FROM todo_connectors)",
		},
		{
			table: "memories",
			create: `CREATE TABLE memories (
				id                INTEGER PRIMARY KEY,
				content           TEXT    NOT NULL,
				created_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + `,
				updated_at        TEXT    NOT NULL DEFAULT ` + nowTaiwan + `,
				chat_id           TEXT,
				message_thread_id TEXT
			)`,
			columns: []string{"id", "content", "created_at", "updated_at", "chat_id", "message_thread_id"},
			selects: []string{"id", "content", toTaiwanOrNow("created_at"), toTaiwanOrNow("updated_at"), "chat_id", "message_thread_id"},
		},
	}
}

// Up rebuilds the todo tables (and memories, for its default times) with foreign keys, AUTOINCREMENT ids, Taiwan time
// text with +08:00 (the UTC text of the Rust implementation is converted) and CHECK constraints, in an order in which
// no table is referenced when it is rebuilt: a dangling reference becomes NULL, a sync link or run of a todo or
// connector that is gone is dropped, an active link without an external id becomes inactive and no todo is deleted.
// Rows that cannot be converted and project names that differ only in letter case are listed first and stop the
// migration before anything changes. The AUTOINCREMENT high-water marks of the connectors and types are kept.
// A database whose todos table is already AUTOINCREMENT is left alone, so it is safe to run repeatedly.
func (*Migrate1795295196) Up(db *gorm.DB) error {
	var definition []string
	if err := db.Raw("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'todos'").Scan(&definition).Error; err != nil {
		return fmt.Errorf("read the todos definition: %w", err)
	}
	if len(definition) == 1 && strings.Contains(definition[0], "AUTOINCREMENT") {
		return nil
	}
	if err := precheckTodoTables(db); err != nil {
		return err
	}
	for _, plan := range todoRebuilds() {
		if err := rebuildTable(db, plan); err != nil {
			return err
		}
	}
	if err := db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_name_lower ON projects (lower(name))").Error; err != nil {
		return fmt.Errorf("index project names: %w", err)
	}
	return nil
}

// precheck is a condition that picks the rows of a table that cannot be migrated.
type precheck struct {
	table, column, idColumn, bad string
}

func todoPrechecks() []precheck {
	var checks []precheck
	instant := func(table, column string, required bool) {
		bad := fmt.Sprintf("%[1]s IS NOT NULL AND trim(%[1]s) != '' AND NOT %[2]s", column, convertible(column))
		if required {
			bad = fmt.Sprintf("%[1]s IS NULL OR trim(%[1]s) = '' OR NOT %[2]s", column, convertible(column))
		}
		checks = append(checks, precheck{table: table, column: column, idColumn: "id", bad: bad})
	}
	for _, column := range []string{"created_at", "updated_at"} {
		instant("todos", column, true)
	}
	instant("todos", "completed_at", false)
	for _, column := range []string{"due_at", "start_at"} {
		checks = append(checks, precheck{table: "todos", column: column, idColumn: "id",
			bad: fmt.Sprintf("%[1]s IS NOT NULL AND trim(%[1]s) != '' AND %[2]s IS NULL", column, wallClock(column))})
	}
	checks = append(checks,
		precheck{table: "todos", column: "params", idColumn: "id", bad: "NULLIF(trim(params), '') IS NOT NULL AND NOT json_valid(params)"},
		precheck{table: "todo_connectors", column: "create_args", idColumn: "id", bad: "NOT json_valid(create_args)"},
		precheck{table: "todo_connectors", column: "status_map", idColumn: "id", bad: "NOT json_valid(status_map)"},
		precheck{table: "todo_connectors", column: "params", idColumn: "id", bad: "NOT json_valid(params)"},
		precheck{table: "todo_connectors", column: "update_args", idColumn: "id", bad: "NULLIF(trim(update_args), '') IS NOT NULL AND NOT json_valid(update_args)"},
		precheck{table: "todo_connectors", column: "update_tool/update_args (must be set together)", idColumn: "id",
			bad: "(NULLIF(trim(update_tool), '') IS NULL) != (NULLIF(trim(update_args), '') IS NULL)"},
	)
	instantLink := func(table, column, idColumn string) {
		checks = append(checks, precheck{table: table, column: column, idColumn: idColumn,
			bad: fmt.Sprintf("%[1]s IS NOT NULL AND trim(%[1]s) != '' AND NOT %[2]s", column, convertible(column))})
	}
	instantLink("todo_sync_links", "last_push_at", "todo_id || '/' || connector_id")
	instantLink("todo_sync_runs", "started_at", "connector_id")
	instantLink("todo_sync_runs", "ended_at", "connector_id")
	return checks
}

// maxListedRows is how many rows of one check an error lists.
const maxListedRows = 20

// precheckTodoTables fails with every row that cannot be migrated and every group of project names that differ only
// in letter case.
func precheckTodoTables(db *gorm.DB) error {
	var problems []error
	for _, check := range todoPrechecks() {
		var ids []string
		query := fmt.Sprintf("SELECT CAST(%s AS TEXT) FROM %s WHERE %s ORDER BY rowid LIMIT %d", check.idColumn, check.table, check.bad, maxListedRows)
		if err := db.Raw(query).Scan(&ids).Error; err != nil {
			return fmt.Errorf("check %s.%s: %w", check.table, check.column, err)
		}
		if len(ids) > 0 {
			problems = append(problems, fmt.Errorf("%s: %s of row %s cannot be migrated", check.table, check.column, strings.Join(ids, ", ")))
		}
	}
	var groups []string
	err := db.Raw("SELECT group_concat(name, ', ') FROM projects GROUP BY lower(name) HAVING count(*) > 1").Scan(&groups).Error
	if err != nil {
		return fmt.Errorf("check the project names: %w", err)
	}
	for _, group := range groups {
		problems = append(problems, fmt.Errorf("projects: names that differ only in letter case: %s", group))
	}
	if len(problems) > 0 {
		return fmt.Errorf("the todo tables cannot be migrated: %w", errors.Join(problems...))
	}
	return nil
}
