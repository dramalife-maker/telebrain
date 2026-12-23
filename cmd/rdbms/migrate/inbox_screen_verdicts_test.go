package migrate

import (
	"io"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// screenVerdictsVersion is the migration of the screening verdicts of unaddressed group messages.
const screenVerdictsVersion = 1798400000

// Feature: 群組訊息初篩結果的資料表
//
//	Scenario: 前一版資料庫升級後有 inbox_screen_verdicts；重跑沒有變化；同一則訊息只有一列；欄位有限制
//	  Given 前一版的資料庫
//	  When 遷移兩次，再寫入各種列
//	  Then 第二次沒有改結構；合法的判斷可寫入；重複的 (chat_id, message_id)、不是 0/1 的 relevant、格式不對的時間被拒
//
// spectra-scenario: inbox-proactive-advice / Unrelated chatter is not analyzed
func Test_Migrate_InboxScreenVerdicts(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(screenVerdictsVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(screenVerdictsVersion))
	schema := func() []string {
		return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'inbox_screen_verdicts' AND sql IS NOT NULL ORDER BY name`)
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(screenVerdictsVersion))
	itselfErr := (&files.Migrate1798400000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || len(first) != 2 || len(schema()) != 2 {
		t.Fatalf("run %v, again %v, itself %v, schema %v", err, againErr, itselfErr, first)
	}
	at := "'2026-12-21 10:00:00+08:00'"
	execAll(ctx, t, db,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 800, 1, `+at+`)`,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 801, 0, `+at+`)`,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-200, 800, 0, `+at+`)`,
	)
	for _, refused := range []string{
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 800, 0, ` + at + `)`,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 802, 2, ` + at + `)`,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 0, 1, ` + at + `)`,
		`INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 803, 1, '2026-12-21T10:00:00Z')`,
	} {
		if err := db.WithContext(ctx).Exec(refused).Error; err == nil {
			t.Errorf("accepted %s", refused)
		}
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_screen_verdicts`, "3")
}

// dropScreenVerdictsVersion is the migration that drops the screening verdicts.
const dropScreenVerdictsVersion = 1798500000

// Feature: 群組訊息初篩結果的資料表
//
//	Scenario: 下一版刪掉 inbox_screen_verdicts 與它的索引；重跑沒有變化
//	  Given 有一筆判斷的資料庫（升到 1798400000）
//	  When 遷移到刪表那一版兩次，再單獨跑一次
//	  Then 表和索引都不在；都沒有錯
func Test_Migrate_DropInboxScreenVerdicts(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(screenVerdictsVersion)); err != nil {
		t.Fatalf("migrate to the screening version: %v", err)
	}
	execAll(ctx, t, db, `INSERT INTO inbox_screen_verdicts (chat_id, message_id, relevant, judged_at) VALUES (-100, 800, 1, '2026-12-21 10:00:00+08:00')`)
	assertRows(ctx, t, db, `SELECT count(*) FROM sqlite_master WHERE name IN ('inbox_screen_verdicts', 'idx_inbox_screen_verdicts_judged_at')`, "2")

	err := runVersions(ctx, db, io.Discard, versionsThrough(dropScreenVerdictsVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(dropScreenVerdictsVersion))
	itselfErr := (&files.Migrate1798500000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil {
		t.Fatalf("run %v, again %v, itself %v", err, againErr, itselfErr)
	}
	assertRows(ctx, t, db, `SELECT count(*) FROM sqlite_master WHERE name IN ('inbox_screen_verdicts', 'idx_inbox_screen_verdicts_judged_at')`, "0")
}
