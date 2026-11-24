package migrate

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const (
	scheduleTablesVersion = 1795285444
	todoTablesVersion     = 1795295196
)

// migratedBefore applies the migrations that come before the version id, so rows can be written the way the Rust
// implementation wrote them.
func migratedBefore(t *testing.T, id int64) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	end := -1
	for index, version := range versions {
		if version.ID == id {
			end = index
		}
	}
	if end < 0 {
		t.Fatalf("version %d is not registered", id)
	}
	if err := runVersions(ctx, db, io.Discard, versions[:end]); err != nil {
		t.Fatal(err)
	}
	return ctx, db
}

func upTodoTables(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795295196{}).Up(tx) })
}

// rustTodoRows is a database as the Rust implementation left it: a connector whose id 7 was issued and deleted
// (3 remains), a type that names a deleted connector, todos that name a deleted type, sync links of todos and
// connectors that are gone, an active link without an external id, and UTC sync times.
var rustTodoRows = []string{
	`INSERT INTO todo_connectors (id, name, url, token, create_tool, create_args, id_path, update_tool, update_args, status_map, params) VALUES
		(3, 'jira', 'http://127.0.0.1:1/mcp', 'secret', 'create_task', '{"name":"{{title}}"}', 'id', 'update_task', '{"task_id":"{{external_id}}"}', '{"open":"未開始","done":"已完成"}', '[]'),
		(7, 'gone', 'http://127.0.0.1:2/mcp', '', 'create_task', '{}', 'id', NULL, NULL, '{}', '[]')`,
	`DELETE FROM todo_connectors WHERE id = 7`,
	`INSERT INTO todo_types (id, name, sort_order, ai_instruction, connector_id) VALUES (1, 'work', 0, '', 3), (2, 'home', 1, '提醒', 99)`,
	`INSERT INTO todo_sync_settings (id, interval_hours, default_connector_id) VALUES (1, 3, 99)`,
	`INSERT INTO todos (id, title, content, status, due_at, start_at, type_id, completed_at, params, created_at, updated_at) VALUES
		(1, '報告', '寫報告', 'doing', '2026-08-02', '2026-08-01 09:00:00+08:00', 1, NULL, '{"k":"v"}', '2026-08-01 08:00:00+08:00', '2026-08-01 08:00:00+08:00'),
		(2, '孤兒', '類型被刪', 'open', '2026-08-03 18:30:00+08:00', NULL, 5, NULL, NULL, '2026-08-01 08:00:00+08:00', '2026-08-01 08:00:00+08:00'),
		(3, '完成', '已做完', 'done', NULL, NULL, 2, '2026-08-01 11:00:00+08:00', NULL, '2026-07-30 08:00:00+08:00', '2026-08-01 11:00:00+08:00'),
		(40, '最後', '會被刪', 'open', NULL, NULL, NULL, NULL, NULL, '2026-08-01 08:00:00+08:00', '2026-08-01 08:00:00+08:00')`,
	`DELETE FROM todos WHERE id = 40`,
	`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error) VALUES
		(1, 3, 'EXT-1', 'h1', '2026-08-01 03:00:00', 1, NULL),
		(2, 3, NULL, '', NULL, 1, NULL),
		(3, 3, 'EXT-3', 'h3', '2026-08-01 04:00:00', 0, 'old error'),
		(999, 3, 'EXT-X', '', NULL, 0, NULL),
		(1, 99, 'EXT-Y', '', NULL, 0, NULL)`,
	`INSERT INTO todo_sync_runs (connector_id, started_at, ended_at, successes, failures, last_error) VALUES
		(3, '2026-08-01 03:00:00', '2026-08-01 03:01:00', 2, 1, 'boom'),
		(99, '2026-08-01 03:00:00', NULL, 0, 0, NULL)`,
}

func migratedRustTodos(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := migratedBefore(t, todoTablesVersion)
	execAll(ctx, t, db, `DELETE FROM projects`, `INSERT INTO projects (id, name, path) VALUES (1, 'Alpha', '/a'), (2, 'beta', '/b')`)
	execWithoutForeignKeys(ctx, t, db, rustTodoRows...)
	return ctx, db
}

func todoSnapshot(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	var snapshot []string
	for _, query := range []string{
		`SELECT 'todo|' || id || '|' || title || '|' || status || '|' || ifnull(type_id, 'null') || '|' || ifnull(due_at, 'null') || '|' || ifnull(start_at, 'null') || '|' || ifnull(completed_at, 'null') || '|' || ifnull(params, 'null') || '|' || created_at FROM todos ORDER BY id`,
		`SELECT 'type|' || id || '|' || name || '|' || ifnull(connector_id, 'null') || '|' || ai_instruction FROM todo_types ORDER BY id`,
		`SELECT 'connector|' || id || '|' || name || '|' || enabled || '|' || create_args || '|' || ifnull(update_tool, 'null') || '|' || ifnull(update_args, 'null') FROM todo_connectors ORDER BY id`,
		`SELECT 'settings|' || id || '|' || interval_hours || '|' || ifnull(default_connector_id, 'null') FROM todo_sync_settings`,
		`SELECT 'link|' || todo_id || '|' || connector_id || '|' || ifnull(external_id, 'null') || '|' || ifnull(last_push_at, 'null') || '|' || active || '|' || ifnull(last_error, 'null') FROM todo_sync_links ORDER BY todo_id, connector_id`,
		`SELECT 'run|' || connector_id || '|' || ifnull(started_at, 'null') || '|' || ifnull(ended_at, 'null') || '|' || successes || '|' || failures FROM todo_sync_runs ORDER BY connector_id`,
	} {
		snapshot = append(snapshot, scanTexts(ctx, t, db, query)...)
	}
	return snapshot
}

// Feature: 待辦資料表重建
//
//	Scenario: Rust 寫的待辦資料保留，孤兒依規則處理，同步時間由 UTC 轉成 +08:00，重跑不變（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given Rust 格式的資料：類型 2 指向已刪的 connector 99、待辦 2 指向不存在的類型 5、連結指向不存在的待辦與 connector、無 external_id 的 active 連結、UTC 的 last_push_at 與 run 時間
//	  When 執行待辦資料表遷移，再執行一次
//	  Then 待辦、類型、connector 全部保留；孤兒的 connector_id、type_id、default_connector_id 變 NULL；指向不存在待辦或 connector 的連結與 run 被丟棄；無 external_id 的 active 連結變 inactive；last_push_at、started_at、ended_at 轉成 +08:00；第二次執行不改任何值；foreign_key_check 無輸出
func Test_Migrate_RebuildsTodoTables_ConvertsRustRows(t *testing.T) {
	ctx, db := migratedRustTodos(t)

	err := upTodoTables(ctx, db)
	first := todoSnapshot(ctx, t, db)
	secondErr := upTodoTables(ctx, db)
	second := todoSnapshot(ctx, t, db)

	want := []string{
		"todo|1|報告|doing|1|2026-08-02|2026-08-01 09:00:00+08:00|null|{\"k\":\"v\"}|2026-08-01 08:00:00+08:00",
		"todo|2|孤兒|open|null|2026-08-03 18:30:00+08:00|null|null|null|2026-08-01 08:00:00+08:00",
		"todo|3|完成|done|2|null|null|2026-08-01 11:00:00+08:00|null|2026-07-30 08:00:00+08:00",
		"type|1|work|3|",
		"type|2|home|null|提醒",
		"connector|3|jira|1|{\"name\":\"{{title}}\"}|update_task|{\"task_id\":\"{{external_id}}\"}",
		"settings|1|3|null",
		"link|1|3|EXT-1|2026-08-01 11:00:00+08:00|1|null",
		"link|2|3|null|null|0|null",
		"link|3|3|EXT-3|2026-08-01 12:00:00+08:00|0|old error",
		"run|3|2026-08-01 11:00:00+08:00|2026-08-01 11:01:00+08:00|2|1",
	}
	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	if err != nil || secondErr != nil || !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) {
		t.Fatalf("errors %v %v\nfirst  %q\nsecond %q\nwant   %q", err, secondErr, first, second, want)
	}
	if len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

// Feature: 待辦資料表重建
//
//	Scenario: id 不會被重用：被刪 connector 留下的高水位保留，待辦改用 AUTOINCREMENT（go-db-cleanup: Todo ids are never reused）
//	  Given Rust 資料：曾發出 connector id 7（已刪、剩 3）、待辦 id 40 已刪（剩 3）、類型最大 id 2
//	  When 遷移後新增 connector、待辦、類型
//	  Then 新 connector id 大於 7；新待辦 id 大於 3 且不會重用已刪的最大 id（刪掉新待辦再新增得到更大的 id）；新類型 id 為 3
func Test_Migrate_RebuiltTodoTables_NeverReuseIDs(t *testing.T) {
	ctx, db := migratedRustTodos(t)
	if err := upTodoTables(ctx, db); err != nil {
		t.Fatal(err)
	}

	execAll(ctx, t, db,
		`INSERT INTO todo_connectors (name, url, create_tool, create_args, id_path, status_map) VALUES ('new', 'http://x', 'c', '{}', 'id', '{}')`,
		`INSERT INTO todos (content) VALUES ('新的')`,
		`INSERT INTO todo_types (name) VALUES ('new')`,
	)
	connector := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM todo_connectors`)
	first := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM todos`)
	execAll(ctx, t, db, `DELETE FROM todos WHERE id = (SELECT max(id) FROM todos)`, `INSERT INTO todos (content) VALUES ('又一個')`)
	second := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM todos`)
	types := scanTexts(ctx, t, db, `SELECT CAST(max(id) AS TEXT) FROM todo_types`)

	if len(connector) != 1 || connector[0] != "8" || len(first) != 1 || first[0] != "4" || len(second) != 1 || second[0] != "5" || len(types) != 1 || types[0] != "3" {
		t.Fatalf("connector %v, todos %v then %v, types %v", connector, first, second, types)
	}
}

// Feature: 待辦資料表重建
//
//	Scenario: 外鍵行為：刪 connector、類型、待辦各自串聯（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given 遷移後的資料（連結 1→3、3→3、run 3，類型 1 綁 connector 3）
//	  When 刪掉 connector 3；另刪類型 2、待辦 1
//	  Then connector 的連結與 run 被刪、類型 1 的 connector_id 變 NULL；刪類型後待辦 3 的 type_id 變 NULL；刪待辦後它的連結被刪
func Test_Migrate_RebuiltTodoTables_ForeignKeysCascade(t *testing.T) {
	ctx, db := migratedRustTodos(t)
	if err := upTodoTables(ctx, db); err != nil {
		t.Fatal(err)
	}

	execAll(ctx, t, db, `DELETE FROM todo_types WHERE id = 2`, `DELETE FROM todos WHERE id = 1`)
	afterTodo := scanTexts(ctx, t, db, `SELECT todo_id || '|' || connector_id FROM todo_sync_links ORDER BY todo_id`)
	typeOfThree := scanTexts(ctx, t, db, `SELECT ifnull(type_id, 'null') FROM todos WHERE id = 3`)
	execAll(ctx, t, db, `DELETE FROM todo_connectors WHERE id = 3`)

	links := scanTexts(ctx, t, db, `SELECT todo_id FROM todo_sync_links`)
	runs := scanTexts(ctx, t, db, `SELECT connector_id FROM todo_sync_runs`)
	typeConnector := scanTexts(ctx, t, db, `SELECT ifnull(connector_id, 'null') FROM todo_types WHERE id = 1`)
	if !reflect.DeepEqual(afterTodo, []string{"2|3", "3|3"}) || !reflect.DeepEqual(typeOfThree, []string{"null"}) || len(links) != 0 || len(runs) != 0 || !reflect.DeepEqual(typeConnector, []string{"null"}) {
		t.Fatalf("after todo %v, type of todo 3 %v, links %v, runs %v, type connector %v", afterTodo, typeOfThree, links, runs, typeConnector)
	}
}

// Feature: 待辦資料表重建
//
//	Scenario: 重建後的表用 CHECK 鎖住格式，預設時間是 +08:00（go-db-cleanup: Todo time and value formats are constrained）
//	  Given 已遷移的資料庫
//	  When 新增沒有時間的待辦與記憶；再分別新增沒有 +08:00 的 created_at、壞的 JSON、active=2 的連結、只有 update_tool 的 connector、壞的 status_map、interval 超出 1–24 的設定
//	  Then 待辦與記憶的 created_at／updated_at 是 +08:00 格式；其餘都被 CHECK 拒絕
func Test_Migrate_RebuiltTodoTables_RejectInvalidValues(t *testing.T) {
	ctx, db := migratedRustTodos(t)
	if err := upTodoTables(ctx, db); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, `INSERT INTO todos (content) VALUES ('預設時間')`, `INSERT INTO memories (content) VALUES ('預設時間')`)
	defaults := scanTexts(ctx, t, db, `SELECT created_at || '/' || updated_at FROM todos WHERE content = '預設時間' UNION ALL SELECT created_at || '/' || updated_at FROM memories WHERE content = '預設時間'`)
	connector := func(columns, values string) error {
		return db.WithContext(ctx).Exec(`INSERT INTO todo_connectors (name, url, create_tool, create_args, id_path, status_map` + columns + `) VALUES ('c` + values).Error
	}
	rejected := map[string]error{
		"created_at":     db.WithContext(ctx).Exec(`INSERT INTO todos (content, created_at) VALUES ('x', '2026-08-01 00:00:00')`).Error,
		"completed_at":   db.WithContext(ctx).Exec(`INSERT INTO todos (content, completed_at) VALUES ('x', 'yesterday')`).Error,
		"due_at":         db.WithContext(ctx).Exec(`INSERT INTO todos (content, due_at) VALUES ('x', '8/1')`).Error,
		"params":         db.WithContext(ctx).Exec(`INSERT INTO todos (content, params) VALUES ('x', '{bad')`).Error,
		"link active":    db.WithContext(ctx).Exec(`INSERT INTO todo_sync_links (todo_id, connector_id, active) VALUES (2, 3, 2)`).Error,
		"link push time": db.WithContext(ctx).Exec(`INSERT INTO todo_sync_links (todo_id, connector_id, last_push_at) VALUES (3, 3, '2026-08-01 03:00:00')`).Error,
		"run time":       db.WithContext(ctx).Exec(`INSERT INTO todo_sync_runs (connector_id, started_at) VALUES (3, '2026-08-01 03:00:00')`).Error,
		"update pair":    connector(", update_tool", "1', 'http://x', 'c', '{}', 'id', '{}', 'u')"),
		"status_map":     connector("", "2', 'http://x', 'c', '{}', 'id', 'not json')"),
		"enabled":        connector(", enabled", "3', 'http://x', 'c', '{}', 'id', '{}', 2)"),
		"interval":       db.WithContext(ctx).Exec(`UPDATE todo_sync_settings SET interval_hours = 25`).Error,
	}

	if len(defaults) != 2 {
		t.Fatalf("defaults = %v", defaults)
	}
	for _, value := range defaults {
		parts := strings.Split(value, "/")
		if len(parts) != 2 || !strings.HasSuffix(parts[0], "+08:00") || !strings.HasSuffix(parts[1], "+08:00") {
			t.Errorf("default time %q is not Taiwan time with an offset", value)
		}
	}
	for name, err := range rejected {
		if err == nil || !strings.Contains(err.Error(), "CHECK") {
			t.Errorf("%s was not rejected by a CHECK: %v", name, err)
		}
	}
}

// Feature: 待辦資料表重建
//
//	Scenario: 索引存在：類型、已完成待辦、連結的 connector，專案名稱不分大小寫唯一（go-db-cleanup: Todo tables enforce referential integrity）
//	  Given 已遷移的資料庫（專案 Alpha 與 beta）
//	  When 查索引並嘗試新增名稱只差大小寫的專案
//	  Then 有 todos(type_id)、已完成待辦部分索引、todo_sync_links(connector_id) 的索引；新增「ALPHA」被唯一索引拒絕
func Test_Migrate_RebuiltTodoTables_HaveIndexes(t *testing.T) {
	ctx, db := migratedRustTodos(t)
	execAll(ctx, t, db, `DELETE FROM projects WHERE id = 1`, `INSERT INTO projects (id, name, path) VALUES (1, 'Alpha', '/a')`)
	if err := upTodoTables(ctx, db); err != nil {
		t.Fatal(err)
	}

	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND name LIKE 'idx\_%' ESCAPE '\' AND tbl_name IN ('todos', 'todo_sync_links', 'projects') ORDER BY name`)
	duplicate := db.WithContext(ctx).Exec(`INSERT INTO projects (name, path) VALUES ('ALPHA', '/x')`).Error
	var steps []struct {
		ID, Parent, NotUsed int
		Detail              string
	}
	planErr := db.WithContext(ctx).Raw(`EXPLAIN QUERY PLAN SELECT id FROM todos WHERE status = 'done' AND completed_at IS NOT NULL ORDER BY completed_at DESC, id DESC`).Scan(&steps).Error
	var plan []string
	for _, step := range steps {
		plan = append(plan, step.Detail)
	}

	want := []string{"idx_projects_name_lower", "idx_todo_sync_links_connector", "idx_todos_completed", "idx_todos_type"}
	if !reflect.DeepEqual(indexes, want) || duplicate == nil || !strings.Contains(duplicate.Error(), "UNIQUE") {
		t.Fatalf("indexes %v, duplicate project %v", indexes, duplicate)
	}
	if planErr != nil || len(plan) == 0 || !strings.Contains(strings.Join(plan, " "), "idx_todos_completed") {
		t.Fatalf("the completed list does not use its index: %v", plan)
	}
}

// Feature: 待辦資料表預檢
//
//	Scenario: 格式不合或名稱重複的列在動手前被列出並中止，資料表維持原樣（go-db-cleanup: Todo time and value formats are constrained）
//	  Given 分別有：無法轉換的 created_at、壞的 connector JSON、只有 update_tool 的 connector、名稱只差大小寫的專案、無法轉換的 last_push_at
//	  When 各自執行遷移
//	  Then 都回錯誤，訊息帶出表名與有問題的 id 或名稱；待辦表沒有被重建（沒有 AUTOINCREMENT）、資料不變
func Test_Migrate_TodoTables_PrecheckRefusesUnconvertibleRows_Table(t *testing.T) {
	tests := []struct {
		name       string
		statements []string
		wantErr    []string
	}{
		{name: "created_at", statements: []string{`UPDATE todos SET created_at = 'garbage' WHERE id = 2`}, wantErr: []string{"todos", "created_at", "2"}},
		{name: "completed_at", statements: []string{`UPDATE todos SET completed_at = '昨天' WHERE id = 3`}, wantErr: []string{"todos", "completed_at", "3"}},
		{name: "due_at", statements: []string{`UPDATE todos SET due_at = '8/3' WHERE id = 2`}, wantErr: []string{"todos", "due_at", "2"}},
		{name: "connector json", statements: []string{`UPDATE todo_connectors SET create_args = '{bad' WHERE id = 3`}, wantErr: []string{"todo_connectors", "create_args", "3"}},
		{name: "update pair", statements: []string{`UPDATE todo_connectors SET update_args = NULL WHERE id = 3`}, wantErr: []string{"todo_connectors", "update_tool", "3"}},
		{name: "todo params", statements: []string{`UPDATE todos SET params = '{bad' WHERE id = 1`}, wantErr: []string{"todos", "params", "1"}},
		{name: "last_push_at", statements: []string{`UPDATE todo_sync_links SET last_push_at = 'later' WHERE todo_id = 1 AND connector_id = 3`}, wantErr: []string{"todo_sync_links", "last_push_at", "1"}},
		{name: "run time", statements: []string{`UPDATE todo_sync_runs SET started_at = 'soon' WHERE connector_id = 3`}, wantErr: []string{"todo_sync_runs", "started_at", "3"}},
		{name: "project names", statements: []string{`UPDATE projects SET name = 'ALPHA' WHERE id = 2`}, wantErr: []string{"projects", "Alpha", "ALPHA"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			ctx, db := migratedRustTodos(t)
			execWithoutForeignKeys(ctx, t, db, testCase.statements...)
			before := todoSnapshot(ctx, t, db)

			err := upTodoTables(ctx, db)

			after := todoSnapshot(ctx, t, db)
			definition := scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE name = 'todos'`)
			if err == nil {
				t.Fatal("the migration accepted the row")
			}
			for _, part := range testCase.wantErr {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("error %q lacks %q", err, part)
				}
			}
			if !reflect.DeepEqual(before, after) || len(definition) != 1 || strings.Contains(definition[0], "AUTOINCREMENT") {
				t.Errorf("tables changed:\nbefore %q\nafter  %q\ndefinition %v", before, after, definition)
			}
		})
	}
}
