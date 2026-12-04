package migrate

import (
	"context"
	"io"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// dropScheduleProjectVersion is the migration that removes the project of schedules and followups.
const dropScheduleProjectVersion = 1796316000

const (
	accessibleProjects = `SELECT a.name || '|' || x.project_id FROM agent_projects x JOIN agents a ON a.id = x.agent_id ORDER BY 1`
	scheduleIndexes    = `SELECT sql FROM sqlite_master WHERE type = 'index' AND tbl_name IN ('schedules', 'followups') AND sql IS NOT NULL ORDER BY name`
)

// openBeforeDroppingScheduleProject is a database of the former version with schedules and followups that name projects.
func openBeforeDroppingScheduleProject(t *testing.T) (context.Context, *gorm.DB) {
	t.Helper()
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropScheduleProjectVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO agents (name, provider_id) VALUES ('claude-code', 1), ('codex', 1)`,
		`INSERT INTO projects (id, name, path) VALUES (11, 'crm', 'C:\crm'), (12, 'docs', 'C:\docs'), (13, 'web', 'C:\web')`,
		`INSERT INTO agent_projects (agent_id, project_id) SELECT id, 11 FROM agents WHERE name = 'claude-code'`,
		`INSERT INTO schedules (id, title, kind, prompt, cron, is_recurring, next_run, chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, paused_at, last_run_at, last_result, last_error) VALUES
			(1, 's1', 'agent', 'p1', '0 0 9 * * *', 1, '2027-01-01 09:00:00+08:00', -100, 5, 'work', 11, 'claude-code', 'm', '2026-12-01 08:00:00+08:00', '2026-12-01 09:00:00+08:00', 'failed', 'boom'),
			(2, 's2', 'agent', 'p2', '0 0 9 * * *', 0, NULL, -100, NULL, 'personal', 12, 'codex', NULL, NULL, NULL, NULL, NULL),
			(3, 's3', 'agent', 'p3', '0 0 9 * * *', 1, NULL, -100, NULL, 'work', 12, 'codex', NULL, NULL, NULL, NULL, NULL),
			(4, 's4', 'static', 'p4', '0 0 9 * * *', 1, NULL, -100, NULL, 'work', 13, NULL, NULL, NULL, NULL, NULL, NULL),
			(5, 's5', 'agent', 'p5', '0 0 9 * * *', 1, NULL, -100, NULL, 'work', 13, 'gone', NULL, NULL, NULL, NULL, NULL),
			(6, 's6', 'agent', 'p6', '0 0 9 * * *', 1, NULL, -100, NULL, 'work', NULL, 'claude-code', NULL, NULL, NULL, NULL, NULL),
			(9, 's9', 'static', 'p9', '0 0 9 * * *', 1, NULL, -100, NULL, 'work', NULL, NULL, NULL, NULL, NULL, NULL, NULL)`,
		`DELETE FROM schedules WHERE id = 9`,
		`INSERT INTO followups (id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, project_id, next_run, attempt_count, result_summary) VALUES
			(1, 'f1', 'p1', -100, 5, 'claude-code', 'm', 12, '2027-01-01 09:00:00+08:00', 2, 'r'),
			(2, 'f2', 'p2', -100, NULL, 'gone', NULL, 13, '2027-01-01 09:00:00+08:00', 0, NULL)`,
	)
	return ctx, db
}

// tableDefinition is the CREATE TABLE of table with single spaces and without the line of project_id.
func tableDefinition(ctx context.Context, t *testing.T, db *gorm.DB, table string) string {
	t.Helper()
	sql := readText(ctx, t, db, `SELECT sql FROM sqlite_master WHERE type = 'table' AND name = '`+table+`'`)
	if len(sql) != 1 {
		t.Fatalf("table %s: %q", table, sql)
	}
	var kept []string
	for _, line := range strings.Split(sql[0], "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "project_id") {
			kept = append(kept, strings.Fields(line)...)
		}
	}
	return strings.Join(kept, " ")
}

// rowsWithoutProject are the rows of table as text, every column but project_id.
func rowsWithoutProject(ctx context.Context, t *testing.T, db *gorm.DB, table string) []string {
	t.Helper()
	columns := readText(ctx, t, db, `SELECT name FROM pragma_table_info('`+table+`') WHERE name != 'project_id' ORDER BY cid`)
	return readText(ctx, t, db, `SELECT quote(`+strings.Join(columns, `) || '|' || quote(`)+`) FROM `+table+` ORDER BY id`)
}

// Feature: 排程與追蹤事項拿掉專案
//
//	Scenario: 指定過的（agent、專案）組合進可存取清單，兩表只少 project_id（schedule-management: Schedule record fields and validation）
//	  Given 排程與追蹤事項指定專案，含重複組合、清單已有的組合、agent_type 為 NULL 與不存在的 agent
//	  When 升級
//	  Then 清單多出對得上的組合且不重複；兩表沒有 project_id，其他欄位定義、列與索引不變；foreign_key_check 空；刪掉的最大 id 不重用
func Test_Migrate_DropScheduleProject_MovesAccess(t *testing.T) {
	ctx, db := openBeforeDroppingScheduleProject(t)
	tables := []string{"schedules", "followups"}
	definitions, rows := map[string]string{}, map[string][]string{}
	for _, table := range tables {
		definitions[table], rows[table] = tableDefinition(ctx, t, db, table), rowsWithoutProject(ctx, t, db, table)
	}
	indexes := readText(ctx, t, db, scheduleIndexes)

	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropScheduleProjectVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	assertRows(ctx, t, db, accessibleProjects, "claude-code|11", "claude-code|12", "codex|12")
	for _, table := range tables {
		assertRows(ctx, t, db, `SELECT name FROM pragma_table_info('`+table+`') WHERE name = 'project_id'`)
		if got := tableDefinition(ctx, t, db, table); got != definitions[table] {
			t.Fatalf("%s definition\n got %s\nwant %s", table, got, definitions[table])
		}
		if got := rowsWithoutProject(ctx, t, db, table); !reflect.DeepEqual(got, rows[table]) {
			t.Fatalf("%s rows %q, before %q", table, got, rows[table])
		}
	}
	if got := readText(ctx, t, db, scheduleIndexes); len(got) != 3 || !reflect.DeepEqual(got, indexes) {
		t.Fatalf("indexes %q, before %q", got, indexes)
	}
	assertRows(ctx, t, db, `SELECT "table" FROM pragma_foreign_key_check`)
	assertRows(ctx, t, db, `SELECT seq FROM sqlite_sequence WHERE name = 'schedules'`, "9")
}

// Feature: 排程與追蹤事項拿掉專案
//
//	Scenario: 再執行一次沒有變化
//	  Given 升級後的資料庫
//	  When 再呼叫一次這個 migration 的 Up
//	  Then 結構、資料與清單不變
func Test_Migrate_DropScheduleProject_RunsTwice(t *testing.T) {
	ctx, db := openBeforeDroppingScheduleProject(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(dropScheduleProjectVersion)); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	snapshot := func() []string {
		all := readText(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('schedules', 'followups') AND sql IS NOT NULL ORDER BY name`)
		all = append(all, rowsWithoutProject(ctx, t, db, "schedules")...)
		all = append(all, rowsWithoutProject(ctx, t, db, "followups")...)
		return append(all, readText(ctx, t, db, accessibleProjects)...)
	}
	before := snapshot()

	err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		for _, version := range versions {
			if version.ID == dropScheduleProjectVersion {
				return version.Func.Up(tx)
			}
		}
		t.Fatal("the version is not registered")
		return nil
	})

	if err != nil || !reflect.DeepEqual(snapshot(), before) {
		t.Fatalf("err %v\nafter %q\nbefore %q", err, snapshot(), before)
	}
}
