package migrate

import (
	"io"
	"testing"
)

// heartbeatPreviewSettingVersion is the migration that deletes the setting of the former calendar preview.
const heartbeatPreviewSettingVersion = 1797200000

// Feature: 行事曆預告併入每日簡報
//
//	Scenario: 殘留的 heartbeat.check_preview 列被刪除，其他心跳設定不動，重跑不出錯（heartbeat: Heartbeat daily briefing）
//	  Given 前一版資料庫的 app_settings 有 heartbeat.check_preview 與其他心跳列
//	  When 遷移兩次
//	  Then 只刪掉 heartbeat.check_preview
//
// spectra-scenario: heartbeat / Schedules come only with the briefing
func Test_Migrate_HeartbeatPreviewSetting_Removed(t *testing.T) {
	ctx, db := openTemporaryDatabase(t)
	if err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatPreviewSettingVersion-1)); err != nil {
		t.Fatalf("migrate to the former version: %v", err)
	}
	execAll(ctx, t, db,
		`DELETE FROM app_settings WHERE key LIKE 'heartbeat.%'`,
		`INSERT INTO app_settings (key, value, updated_at) VALUES ('heartbeat.check_preview', 'true', '2026-12-11 10:00:00+08:00'), ('heartbeat.check_briefing', 'false', '2026-12-11 10:00:00+08:00'), ('heartbeat.check_due', 'true', '2026-12-11 10:00:00+08:00')`,
	)

	err := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatPreviewSettingVersion))
	againErr := runVersions(ctx, db, io.Discard, versionsThrough(heartbeatPreviewSettingVersion))

	if err != nil || againErr != nil {
		t.Fatalf("run %v, again %v", err, againErr)
	}
	assertRows(ctx, t, db, `SELECT key FROM app_settings WHERE key LIKE 'heartbeat.%' ORDER BY key`, "heartbeat.check_briefing", "heartbeat.check_due")
}
