package migrate

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const todoSyncConstraintsVersion = 1795298524

func upTodoSyncConstraints(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1795298524{}).Up(tx) })
}

// migratedTodoSyncRows is a database that went through go-db-cleanup and holds sync data: a connector, todos, an
// active link, an inactive link that failed before it got an external id, and an active link without an external id.
func migratedTodoSyncRows(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := migratedBefore(t, todoSyncConstraintsVersion)
	execAll(ctx, t, db,
		`INSERT INTO todo_connectors (id, name, url, create_tool, create_args, id_path, update_tool, update_args, status_map, params) VALUES
			(1, 'jira', 'http://x', 'create_task', '{}', 'id', 'update_task', '{}', '{"open":"o","doing":"d","done":"x","cancelled":null}', '[]')`,
		`INSERT INTO todos (id, title, content) VALUES (1, 'a', 'a'), (2, 'b', 'b'), (3, 'c', 'c')`,
		`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, args_hash, last_push_at, active) VALUES
			(1, 1, 'EXT-1', 'h', '2026-08-01 11:00:00+08:00', 1),
			(2, 1, NULL, '', NULL, 0)`,
		`INSERT INTO todo_sync_runs (connector_id, started_at, ended_at, successes, failures) VALUES (1, '2026-08-01 11:00:00+08:00', '2026-08-01 11:01:00+08:00', 1, 0)`,
		`INSERT INTO todo_sync_settings (id, interval_hours) VALUES (1, 3)`,
	)
	return ctx, db
}

func syncSnapshot(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT 'link|' || todo_id || '|' || connector_id || '|' || ifnull(external_id, 'null') || '|' || args_hash || '|' || ifnull(last_push_at, 'null') || '|' || active || '|' || ifnull(last_error, 'null') FROM todo_sync_links
		UNION ALL SELECT 'connector|' || id || '|' || name || '|' || params FROM todo_connectors
		UNION ALL SELECT 'run|' || connector_id || '|' || successes FROM todo_sync_runs
		ORDER BY 1`)
}

// Feature: 待辦同步約束
//
//	Scenario: 沒有 external_id 的 active 連結降為 inactive，其餘資料保留，foreign_key_check 無輸出，重跑不變（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 一個 active 連結（有 external_id）、一個 inactive 連結、一個 active 但沒有 external_id 的連結與一個 active 但 external_id 為空字串的連結
//	  When 執行約束遷移，再執行一次
//	  Then 有 external_id 的 active 連結不變；另外兩個 active 連結變 inactive、其餘欄位保留；第二次執行結果相同；foreign_key_check 無輸出
func Test_Migrate_TodoSyncConstraints_KeepsDataAndDemotesIncompleteLinks(t *testing.T) {
	ctx, db := migratedTodoSyncRows(t)
	execAll(ctx, t, db, `INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active, last_error) VALUES (3, 1, NULL, 1, 'later')`)
	execAll(ctx, t, db, `INSERT INTO todos (id, title, content) VALUES (4, 'd', 'd')`, `INSERT INTO todo_connectors (id, name, url, create_tool, create_args, id_path, status_map) VALUES (2, 'second', 'http://y', 'c', '{}', 'id', '{}')`,
		`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active) VALUES (4, 2, '', 1)`)

	err := upTodoSyncConstraints(ctx, db)
	first := syncSnapshot(ctx, t, db)
	secondErr := upTodoSyncConstraints(ctx, db)
	second := syncSnapshot(ctx, t, db)

	want := []string{
		"connector|1|jira|[]",
		"connector|2|second|[]",
		"link|1|1|EXT-1|h|2026-08-01 11:00:00+08:00|1|null",
		"link|2|1|null||null|0|null",
		"link|3|1|null||null|0|later",
		"link|4|2|null||null|0|null",
		"run|1|1",
	}
	violations := scanTexts(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	if err != nil || secondErr != nil || !reflect.DeepEqual(first, want) || !reflect.DeepEqual(second, want) || len(violations) != 0 {
		t.Fatalf("errors %v %v, violations %v\nfirst  %q\nsecond %q\nwant   %q", err, secondErr, violations, first, second, want)
	}
}

// Feature: 待辦同步約束
//
//	Scenario: 每條約束都擋下不合格的資料（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 已套用約束遷移的資料庫
//	  When 分別寫入：params 不是陣列的 connector（新增與更新）、enabled=2、壞 JSON、update 不成對、id 不是 1 的設定、間隔超出 1–24、壞的待辦狀態、壞的待辦 params、active 沒有 external_id（新增與更新）、同一待辦第二個 active 連結、沒有 +08:00 的 last_push_at 與 run 時間
//	  Then 全部被拒絕，且訊息指出約束
func Test_Migrate_TodoSyncConstraints_RejectInvalidData(t *testing.T) {
	ctx, db := migratedTodoSyncRows(t)
	execAll(ctx, t, db, `INSERT INTO todo_connectors (id, name, url, create_tool, create_args, id_path, status_map) VALUES (2, 'second', 'http://y', 'c', '{}', 'id', '{}')`)
	if err := upTodoSyncConstraints(ctx, db); err != nil {
		t.Fatal(err)
	}
	exec := func(statement string) error { return db.WithContext(ctx).Exec(statement).Error }
	connector := `INSERT INTO todo_connectors (name, url, create_tool, create_args, id_path, status_map`
	rejected := map[string]error{
		"params insert":    exec(connector + `, params) VALUES ('p1', 'http://x', 'c', '{}', 'id', '{}', '{"a":1}')`),
		"params update":    exec(`UPDATE todo_connectors SET params = '"text"' WHERE id = 1`),
		"enabled":          exec(connector + `, enabled) VALUES ('e', 'http://x', 'c', '{}', 'id', '{}', 2)`),
		"create_args":      exec(connector + `) VALUES ('j', 'http://x', 'c', '{bad', 'id', '{}')`),
		"update pair":      exec(connector + `, update_tool) VALUES ('u', 'http://x', 'c', '{}', 'id', '{}', 'tool')`),
		"settings id":      exec(`INSERT INTO todo_sync_settings (id, interval_hours) VALUES (2, 3)`),
		"interval":         exec(`UPDATE todo_sync_settings SET interval_hours = 0`),
		"todo status":      exec(`UPDATE todos SET status = 'weird' WHERE id = 1`),
		"todo params":      exec(`UPDATE todos SET params = '{bad' WHERE id = 1`),
		"active insert":    exec(`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active) VALUES (3, 1, NULL, 1)`),
		"active empty":     exec(`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active) VALUES (3, 1, '', 1)`),
		"active update":    exec(`UPDATE todo_sync_links SET external_id = NULL WHERE todo_id = 1`),
		"one active":       exec(`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active) VALUES (1, 2, 'EXT-2', 1)`),
		"last push time":   exec(`UPDATE todo_sync_links SET last_push_at = '2026-08-01 03:00:00' WHERE todo_id = 1`),
		"run started time": exec(`UPDATE todo_sync_runs SET started_at = '2026-08-01 03:00:00'`),
		"run ended time":   exec(`UPDATE todo_sync_runs SET ended_at = 'later'`),
	}

	for name, err := range rejected {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Feature: 待辦同步約束
//
//	Scenario: 合法的資料仍可寫入（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 已套用約束遷移的資料庫
//	  When 寫入 params 為陣列的 connector、inactive 且沒有 external_id 的連結、有 external_id 的 active 連結
//	  Then 都成功
func Test_Migrate_TodoSyncConstraints_AcceptValidData(t *testing.T) {
	ctx, db := migratedTodoSyncRows(t)
	if err := upTodoSyncConstraints(ctx, db); err != nil {
		t.Fatal(err)
	}

	errs := []error{
		db.WithContext(ctx).Exec(`INSERT INTO todo_connectors (name, url, create_tool, create_args, id_path, status_map, params) VALUES ('ok', 'http://x', 'c', '{}', 'id', '{}', '[{"name":"a"}]')`).Error,
		db.WithContext(ctx).Exec(`UPDATE todo_connectors SET params = '[]' WHERE id = 1`).Error,
		db.WithContext(ctx).Exec(`INSERT INTO todo_sync_links (todo_id, connector_id, external_id, active, last_error) VALUES (3, 1, NULL, 0, 'x')`).Error,
		db.WithContext(ctx).Exec(`UPDATE todo_sync_links SET active = 1, external_id = 'EXT-2' WHERE todo_id = 3`).Error,
	}

	for index, err := range errs {
		if err != nil {
			t.Errorf("statement %d: %v", index, err)
		}
	}
}

// Feature: 待辦同步約束
//
//	Scenario: params 不是陣列的 connector 在動手前被列出並中止（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 一個 params 是物件的 connector（id 1）
//	  When 執行約束遷移
//	  Then 回傳錯誤並列出 todo_connectors 與 id 1；連結資料表維持原樣
func Test_Migrate_TodoSyncConstraints_PrecheckListsNonArrayParams(t *testing.T) {
	ctx, db := migratedTodoSyncRows(t)
	execAll(ctx, t, db, `UPDATE todo_connectors SET params = '{}' WHERE id = 1`)
	before := syncSnapshot(ctx, t, db)

	err := upTodoSyncConstraints(ctx, db)

	after := syncSnapshot(ctx, t, db)
	if err == nil || !strings.Contains(err.Error(), "todo_connectors") || !strings.Contains(err.Error(), "params") || !strings.Contains(err.Error(), "1") || !reflect.DeepEqual(before, after) {
		t.Fatalf("err %v\nbefore %q\nafter  %q", err, before, after)
	}
}
