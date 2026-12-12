package migrate

import (
	"io"
	"slices"
	"testing"
)

// heartbeatBriefingVersion is the migration that adds the briefing kind to heartbeat_notices.
const heartbeatBriefingVersion = 1797100000

// Feature: 心跳每日簡報的紀錄
//
//	Scenario: 遷移後 heartbeat_notices 接受 briefing，原有的列保留，表仍是 WITHOUT ROWID；重跑沒有變化
//	  Given 前一版的資料庫有一筆 overdue 紀錄，而且 briefing 寫不進去
//	  When 遷移兩次
//	  Then 原有那筆還在，可以寫入 briefing，不認得的 kind 仍被拒，結構兩次相同
//
// spectra-scenario: heartbeat / Briefing once a day
func Test_Migrate_HeartbeatBriefingKind_AcceptsBriefingAndKeepsRows(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatBriefingVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO heartbeat_notices (subject, kind, last_notified_at) VALUES ('todo:1', 'overdue', '2026-12-11 09:00:00+08:00')`)
	const briefing = `INSERT INTO heartbeat_notices (subject, kind, last_notified_at) VALUES ('briefing:2026-12-12', 'briefing', '2026-12-12 08:00:00+08:00')`
	if err := db.WithContext(ctx).Exec(briefing).Error; err == nil {
		t.Fatal("the former table took a briefing row")
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatBriefingVersion))
	first := heartbeatSchema(ctx, t, db)
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatBriefingVersion))
	second := heartbeatSchema(ctx, t, db)

	if err != nil || againErr != nil || !slices.Equal(first, second) {
		t.Fatalf("run %v, again %v, schema %q then %q", err, againErr, first, second)
	}
	if err := db.WithContext(ctx).Exec(briefing).Error; err != nil {
		t.Fatalf("briefing row: %v", err)
	}
	if err := db.WithContext(ctx).Exec(`INSERT INTO heartbeat_notices (subject, kind, last_notified_at) VALUES ('todo:2', 'urgent', '2026-12-12 08:00:00+08:00')`).Error; err == nil {
		t.Fatal("an unknown kind was taken")
	}
	assertRows(ctx, t, db, `SELECT subject || ' ' || kind FROM heartbeat_notices ORDER BY subject`, "briefing:2026-12-12 briefing", "todo:1 overdue")
	assertRows(ctx, t, db, `SELECT count(*) FROM pragma_table_list WHERE name = 'heartbeat_notices' AND wr = 1`, "1")
}
