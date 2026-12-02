package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"

	"gorm.io/gorm"
)

const paramOptionsVersion = 1796195085

func upParamOptions(ctx context.Context, db *gorm.DB) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return (&files.Migrate1796195085{}).Up(tx) })
}

const (
	seedConnectors = `INSERT INTO todo_connectors (id, name, url, create_tool, create_args, id_path, status_map) VALUES
		(1, 'a', 'http://x', 'c', '{}', 'id', '{}'), (2, 'b', 'http://y', 'c', '{}', 'id', '{}')`
	seedFetches = `INSERT INTO todo_connector_param_option_fetches (connector_id, param_name, source_hash, attempted_at, fetched_at) VALUES
		(1, 'project', 'h', '2026-12-02 10:00:00+08:00', '2026-12-02 10:00:00+08:00'),
		(1, 'owner', 'h', '2026-12-02 10:00:00+08:00', NULL),
		(2, 'project', 'h', '2026-12-02 10:00:00+08:00', '2026-12-02 10:00:00+08:00')`
	seedOptions = `INSERT INTO todo_connector_param_options (connector_id, param_name, value, label, sort_order) VALUES
		(1, 'project', 'p-1', 'Alpha', 0), (1, 'project', 'p-2', 'Beta', 1), (2, 'project', 'p-1', 'Alpha', 0)`
	countOptions = `SELECT connector_id || '|' || param_name || '|' || count(*) FROM todo_connector_param_options GROUP BY connector_id, param_name ORDER BY 1`
)

// Feature: 連接器參數選項快取資料表
//
//	Scenario: 全新資料庫建好兩張表，重跑遷移沒有錯誤，兩張表的外鍵指向 todo_connectors 與抓取列
func Test_Migrate_ParamOptions_CreatesTheTablesAndRunsAgainWithoutError(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)

	err := Run(ctx, db, io.Discard)
	againErr := upParamOptions(ctx, db)

	fetchKeys := scanTexts(ctx, t, db, `SELECT "table" || '>' || "from" || '>' || on_delete FROM pragma_foreign_key_list('todo_connector_param_option_fetches')`)
	optionKeys := scanTexts(ctx, t, db, `SELECT "table" || '>' || "from" || '>' || on_delete FROM pragma_foreign_key_list('todo_connector_param_options') ORDER BY 1`)
	if err != nil || againErr != nil ||
		!slices.Equal(fetchKeys, []string{"todo_connectors>connector_id>CASCADE"}) ||
		!slices.Equal(optionKeys, []string{"todo_connector_param_option_fetches>connector_id>CASCADE", "todo_connector_param_option_fetches>param_name>CASCADE"}) {
		t.Fatalf("run %v, again %v, fetch keys %v, option keys %v", err, againErr, fetchKeys, optionKeys)
	}
}

// Feature: 連接器參數選項快取資料表
//
//	Scenario: 刪除連接器時抓取列與選項一併刪除，其他連接器不受影響
func Test_Migrate_ParamOptions_DeletingAConnectorDeletesItsFetchesAndOptions(t *testing.T) {
	ctx, db := migratedBefore(t, paramOptionsVersion)
	if err := upParamOptions(ctx, db); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, seedConnectors, seedFetches, seedOptions)

	execAll(ctx, t, db, `DELETE FROM todo_connectors WHERE id = 1`)

	options := scanTexts(ctx, t, db, countOptions)
	fetches := scanTexts(ctx, t, db, `SELECT connector_id || '|' || param_name FROM todo_connector_param_option_fetches`)
	if !slices.Equal(options, []string{"2|project|1"}) || !slices.Equal(fetches, []string{"2|project"}) {
		t.Fatalf("options %v, fetches %v", options, fetches)
	}
}

// Feature: 連接器參數選項快取資料表
//
//	Scenario: 刪除抓取列時該參數的選項一併刪除，同連接器的其他參數不受影響
func Test_Migrate_ParamOptions_DeletingAFetchRowDeletesItsOptions(t *testing.T) {
	ctx, db := migratedBefore(t, paramOptionsVersion)
	if err := upParamOptions(ctx, db); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, seedConnectors, seedFetches, seedOptions)

	execAll(ctx, t, db, `DELETE FROM todo_connector_param_option_fetches WHERE connector_id = 1 AND param_name = 'project'`)

	options := scanTexts(ctx, t, db, countOptions)
	if !slices.Equal(options, []string{"2|project|1"}) {
		t.Fatalf("options %v", options)
	}
}

// Feature: 連接器參數選項快取資料表
//
//	Scenario: 選項沒有抓取列、值為空或過長、標籤為空或過長、時間格式不對都被拒絕
func Test_Migrate_ParamOptions_RefusesRowsThatBreakTheConstraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	execAll(ctx, t, db, seedConnectors, seedFetches)
	exec := func(statement string, arguments ...any) error {
		return db.WithContext(ctx).Exec(statement, arguments...).Error
	}
	insertOption := `INSERT INTO todo_connector_param_options (connector_id, param_name, value, label, sort_order) VALUES (?, ?, ?, ?, 0)`

	refused := map[string]error{
		"no fetch row":    exec(insertOption, 1, "other", "v", "l"),
		"empty value":     exec(insertOption, 1, "project", "", "l"),
		"long value":      exec(insertOption, 1, "project", string(make([]byte, 501)), "l"),
		"empty label":     exec(insertOption, 1, "project", "v", ""),
		"long label":      exec(insertOption, 1, "project", "v", string(make([]byte, 101))),
		"attempt time":    exec(`UPDATE todo_connector_param_option_fetches SET attempted_at = '2026-12-02 10:00:00'`),
		"fetch time":      exec(`UPDATE todo_connector_param_option_fetches SET fetched_at = 'later'`),
		"no connector":    exec(`INSERT INTO todo_connector_param_option_fetches (connector_id, param_name, source_hash, attempted_at) VALUES (9, 'p', 'h', '2026-12-02 10:00:00+08:00')`),
		"duplicate value": nil,
	}
	execAll(ctx, t, db, `INSERT INTO todo_connector_param_options (connector_id, param_name, value, label, sort_order) VALUES (1, 'project', 'v', 'l', 0)`)
	refused["duplicate value"] = exec(insertOption, 1, "project", "v", "again")

	for name, err := range refused {
		if err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
