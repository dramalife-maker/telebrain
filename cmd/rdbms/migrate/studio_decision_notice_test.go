package migrate

import (
	"io"
	"testing"

	"telebrain/cmd/rdbms/migrate/files"
)

// decisionNoticeVersion is the migration of the Telegram message that shows the waiting studio decisions.
const decisionNoticeVersion = 1798900000

// Feature: 工作室決定通知的資料表
//
//	Scenario: 前一版升級後有 studio_decision_notice；重跑沒有變化；最多一列
//	  Given 前一版的資料庫
//	  When 遷移兩次，再寫入各種列
//	  Then 結構沒有再變；第二列、不是 JSON 物件的內容、不是正數的訊息編號、UTC 的時間都被擋
//
// spectra-scenario: studio-decisions / Another decision while one waits
func Test_Migrate_StudioDecisionNotice(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(decisionNoticeVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}

	err := runVersions(ctx, db, io.Discard, versionsThrough(decisionNoticeVersion))
	schema := func() []string {
		return scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name = 'studio_decision_notice' AND sql IS NOT NULL`)
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(decisionNoticeVersion))
	itselfErr := (&files.Migrate1798900000{}).Up(db.WithContext(ctx))

	if err != nil || againErr != nil || itselfErr != nil || len(first) != 1 || first[0] != schema()[0] {
		t.Fatalf("run %v, again %v, itself %v, schema %q then %q", err, againErr, itselfErr, first, schema())
	}
	row := func(id, message, shown, at string) string {
		return `INSERT INTO studio_decision_notice (id, chat_id, message_id, shown_json, sent_at) VALUES (` + id + `, 1001, ` + message + `, '` + shown + `', '` + at + `')`
	}
	at := "2026-12-26 10:00:00+08:00"
	for name, refused := range map[string]string{
		"content that is not JSON": row("1", "70", "工作室有 1 項", at),
		"content that is a list":   row("1", "70", "[]", at),
		"message id 0":             row("1", "0", "{}", at),
		"time in UTC":              row("1", "70", "{}", "2026-12-26T02:00:00Z"),
	} {
		if err := db.WithContext(ctx).Exec(refused).Error; err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	execAll(ctx, t, db, row("1", "70", "{}", at))
	for _, id := range []string{"1", "2", "NULL"} {
		if err := db.WithContext(ctx).Exec(row(id, "71", "{}", at)).Error; err == nil {
			t.Errorf("accepted a second row with id %s", id)
		}
	}
}
