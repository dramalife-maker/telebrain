package migrate

import (
	"io"
	"testing"
)

// adviceSendSettingVersion is the migration that deletes the setting of the former advice sending switch.
const adviceSendSettingVersion = 1797000000

// Feature: 建議一鍵代發內建
//
//	Scenario: 殘留的 features.advice_send 列被刪除，其他設定不動，重跑不出錯（advice-send: Advice sending is always available）
//	  Given 前一版資料庫的 app_settings 有 features.advice_send 與 features.todo_sync
//	  When 遷移兩次
//	  Then 只剩 features.todo_sync
//
// spectra-scenario: advice-send / Stale setting row is removed
func Test_Migrate_AdviceSendSetting_Removed(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(adviceSendSettingVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`DELETE FROM app_settings WHERE key IN ('features.advice_send', 'features.todo_sync')`,
		`INSERT INTO app_settings (key, value, updated_at) VALUES ('features.advice_send', 'true', '2026-12-10 10:00:00+08:00'), ('features.todo_sync', 'true', '2026-12-10 10:00:00+08:00')`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(adviceSendSettingVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(adviceSendSettingVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT key FROM app_settings WHERE key LIKE 'features.%' ORDER BY key`, "features.todo_sync")
}
