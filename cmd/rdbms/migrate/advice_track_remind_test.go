package migrate

import (
	"io"
	"strings"
	"testing"
)

// trackRemindVersion is the migration that adds the next reminder of a tracked advice.
const trackRemindVersion = 1797700000

// Feature: 追蹤提醒時間欄位
//
//	Scenario: 建議加 track_next_remind_at（可為空，舊列為空），只收 +08:00 時間，重跑沒有變化
//	  Given 前一版資料庫有一筆建議
//	  When 遷移兩次，再寫入各種值
//	  Then 舊列為 NULL；第二次沒有改結構；沒有時區的值被拒；+08:00 的值可寫入
//
// spectra-scenario: inbox-tracking / Tracking reminders repeat until closed
func Test_Migrate_TrackRemindColumn_AddedOnce(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(trackRemindVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (1, -100, 's', 1)`)

	err := runVersions(ctx, db, io.Discard, versionsThrough(trackRemindVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'inbox_advice_batches' AND sql IS NOT NULL ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(trackRemindVersion))

	if err != nil || againErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, schema changed %v", err, againErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_advice_batches WHERE track_next_remind_at IS NULL`, "1")
	if db.WithContext(ctx).Exec(`UPDATE inbox_advice_batches SET track_next_remind_at = '2026-12-18 10:00:00'`).Error == nil {
		t.Error("a time without zone was accepted")
	}
	execAll(ctx, t, db, `UPDATE inbox_advice_batches SET track_next_remind_at = '2026-12-18 10:00:00+08:00'`)
}
