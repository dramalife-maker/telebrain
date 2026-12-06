package migrate

import (
	"io"
	"strings"
	"testing"
)

// autoAskVersion is the migration that adds the columns of automatic asking.
const autoAskVersion = 1796540000

// Feature: 自動詢問的資料欄位
//
//	Scenario: 白名單加 allow_auto_ask（預設 0，只接受 0／1），建議加 auto_ask_fingerprint 與 owner_acted_at（可為空，舊列為空），重跑沒有變化
//	  Given 前一版資料庫有一筆白名單與一筆建議
//	  When 遷移兩次，再寫入各種值
//	  Then 舊列的新欄位為預設或 NULL；第二次沒有改結構；allow_auto_ask 為 2 與非 +08:00 的 owner_acted_at 被拒；合法值可寫入
//
// spectra-scenario: advice-auto-ask / Automatic asking is opt-in per feature and per chat
func Test_Migrate_AutoAskColumns_AddedOnceWithSafeDefaults(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(autoAskVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`INSERT INTO inbox_whitelist (chat_id, kind, label) VALUES (-100, 'group', '業務群')`,
		`INSERT INTO inbox_advice_batches (id, source_chat_id, input_snapshot, home_chat_id) VALUES (1, -100, 's', 1)`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(autoAskVersion))
	schema := func() string {
		return strings.Join(scanTexts(ctx, t, db, `SELECT sql FROM sqlite_master WHERE tbl_name IN ('inbox_whitelist', 'inbox_advice_batches') AND type = 'table' ORDER BY name`), "\n")
	}
	first := schema()
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(autoAskVersion))

	if err != nil || againErr != nil || first != schema() {
		t.Fatalf("run %v, again %v, schema changed %v", err, againErr, first != schema())
	}
	assertRows(ctx, t, db, `SELECT allow_auto_ask FROM inbox_whitelist`, "0")
	assertRows(ctx, t, db, `SELECT count(*) FROM inbox_advice_batches WHERE auto_ask_fingerprint IS NULL AND owner_acted_at IS NULL`, "1")
	for name, statement := range map[string]string{
		"allow_auto_ask of 2":         `UPDATE inbox_whitelist SET allow_auto_ask = 2`,
		"allow_auto_ask null":         `UPDATE inbox_whitelist SET allow_auto_ask = NULL`,
		"owner_acted_at without zone": `UPDATE inbox_advice_batches SET owner_acted_at = '2026-12-07 10:00:00'`,
	} {
		if db.WithContext(ctx).Exec(statement).Error == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	execAll(ctx, t, db,
		`UPDATE inbox_whitelist SET allow_auto_ask = 1`,
		`UPDATE inbox_advice_batches SET auto_ask_fingerprint = 'abc123', owner_acted_at = '2026-12-07 10:00:00+08:00'`,
	)
}
