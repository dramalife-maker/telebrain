package migrate

import (
	"context"
	"io"
	"slices"
	"testing"

	"gorm.io/gorm"
)

// heartbeatNoticesVersion is the migration that creates heartbeat_notices and heartbeat_deliveries.
const heartbeatNoticesVersion = 1796560000

func heartbeatSchema(ctx context.Context, t *testing.T, db *gorm.DB) []string {
	t.Helper()
	return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('heartbeat_notices', 'heartbeat_deliveries') AND sql IS NOT NULL ORDER BY name`)
}

// Feature: 心跳已提過的紀錄表
//
//	Scenario: 建立兩張表與一個索引，重跑沒有變化；heartbeat_notices 是 WITHOUT ROWID
//	  Given 前一版的資料庫
//	  When 遷移兩次
//	  Then 兩張表與 idx_heartbeat_deliveries_at 存在，第二次沒有改結構
//
// spectra-scenario: heartbeat / Heartbeat reports each finding once per state
func Test_Migrate_HeartbeatNotices_CreatesTablesOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatNoticesVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatNoticesVersion))
	first := heartbeatSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatNoticesVersion))
	second := heartbeatSchema(ctx, t, db)

	tables := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'table' AND name LIKE 'heartbeat_%' ORDER BY name`)
	indexes := scanTexts(ctx, t, db, `SELECT name FROM sqlite_master WHERE type = 'index' AND sql IS NOT NULL AND tbl_name LIKE 'heartbeat_%' ORDER BY name`)
	if err != nil || againErr != nil || !slices.Equal(first, second) || !slices.Equal(tables, []string{"heartbeat_deliveries", "heartbeat_notices"}) || !slices.Equal(indexes, []string{"idx_heartbeat_deliveries_at"}) {
		t.Fatalf("run %v, again %v, tables %v, indexes %v", err, againErr, tables, indexes)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_table_list WHERE name = 'heartbeat_notices' AND wr = 1`, "1")
}

// Feature: 心跳已提過的紀錄表
//
//	Scenario: CHECK 擋下空 subject、不認得的 kind、非 +08:00 的時間；同一個 (subject, kind) 只有一列，改 kind 可並存
//	  Given 已遷移的資料庫
//	  When 寫入各種不合格與合格的列
//	  Then 不合格的全部被拒；合格的可寫入；同 (subject, kind) 的第二筆被拒
//
// spectra-scenario: heartbeat / Heartbeat reports each finding once per state
func Test_Migrate_HeartbeatNotices_Constraints(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatNoticesVersion)); err != nil {
		t.Fatal(err)
	}
	const head = `INSERT INTO heartbeat_notices (subject, kind, last_notified_at) VALUES `
	bad := map[string]string{
		"empty subject":       head + `('', 'overdue', '2026-12-07 10:00:00+08:00')`,
		"unknown kind":        head + `('todo:1', 'urgent', '2026-12-07 10:00:00+08:00')`,
		"utc time":            head + `('todo:1', 'overdue', '2026-12-07 02:00:00')`,
		"time with Z":         head + `('todo:1', 'overdue', '2026-12-07 02:00:00Z')`,
		"null time":           head + `('todo:1', 'overdue', NULL)`,
		"delivery utc time":   `INSERT INTO heartbeat_deliveries (delivered_at) VALUES ('2026-12-07 02:00:00')`,
		"delivery null":       `INSERT INTO heartbeat_deliveries (delivered_at) VALUES (NULL)`,
		"delivery zone shift": `INSERT INTO heartbeat_deliveries (delivered_at) VALUES ('2026-12-07 02:00:00+00:00')`,
	}
	for name, statement := range bad {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	execAll(ctx, t, db,
		head+`('todo:1', 'due_soon', '2026-12-07 10:00:00+08:00')`,
		head+`('todo:1', 'overdue', '2026-12-07 10:00:00+08:00')`,
		head+`('preview:2026-12-07', 'preview', '2026-12-07 08:00:00+08:00')`,
		`INSERT INTO heartbeat_deliveries (delivered_at) VALUES ('2026-12-07 10:00:00+08:00')`,
	)
	if db.WithContext(ctx).Exec(head+`('todo:1', 'overdue', '2026-12-07 11:00:00+08:00')`).Error == nil {
		t.Error("a second row for the same subject and kind was accepted")
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM heartbeat_notices`, "3")
}
