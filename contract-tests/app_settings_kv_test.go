package contracttests

import (
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: key-value 設定的升級
//
//	Scenario: 舊的寬表升級後每個值都在原來的設定下，機密仍被遮罩，狀態旗標保留（settings-sqlite-store: Upgrade keeps every value）
//	  Given 跑過的實例停下後改回舊的寬表，改了心跳間隔、保留天數，下一步清單標為已收起，沒有 key-value 的遷移紀錄
//	  When 重新啟動
//	  Then 執行中；設定 API 回新的心跳間隔與保留天數，bot token 與 MCP token 是遮罩保留值；GET /api/onboarding 的 dismissed 為 true
//
// spectra-scenario: settings-sqlite-store / Upgrade keeps every value
func Test_Upgrade_AppSettingsKeyValue_KeepsEveryValue(t *testing.T) {
	verifies(t, "settings-sqlite-store", "Migration converts the wide app_settings row to key-value rows")
	ctx, inst := startInstance(t)
	inst.Stop()
	harness.ExecSQL(t, inst, wideSettings+`
UPDATE app_settings SET heartbeat_interval_minutes = 7, inbox_raw_retention_days = 11, onboarding_checklist_dismissed = 1;`)

	inst.Restart(ctx, t)

	config := loadConfigObject(ctx, t, inst)
	heartbeat, inbox, chat, mcp := readObject(t, config, "heartbeat"), readObject(t, config, "inbox"), readObject(t, config, "chat"), readObject(t, config, "mcp")
	onboarding := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/onboarding", nil).DecodeObject(t)
	if heartbeat["interval_minutes"] != float64(7) || inbox["raw_retention_days"] != float64(11) || chat["token"] != "__KEEP__" || mcp["token"] != "__KEEP__" || onboarding["dismissed"] != true {
		t.Fatalf("heartbeat %v, inbox %v, chat token %v, mcp token %v, onboarding %v", heartbeat, inbox["raw_retention_days"], chat["token"], mcp["token"], onboarding)
	}
}

// Feature: 設定頁存檔不寫狀態旗標
//
//	Scenario: user client 已設定的旗標由登入寫入，設定頁存檔帶 false 也不會改它（settings-sqlite-store: Settings save keeps state flags）
//	  Given 執行中的實例，user client 已設定的旗標為 true（資料庫直接寫入）
//	  When 設定頁存檔，body 的 inbox.user_client_configured 為 false，改了心跳間隔
//	  Then 存檔成功；再讀設定，旗標仍是 true，心跳間隔是新值
//
// spectra-scenario: settings-sqlite-store / Settings save keeps state flags
func Test_Settings_Save_LeavesTheUserClientFlagAlone(t *testing.T) {
	verifies(t, "settings-sqlite-store", "Settings saves write only changed keys and never state flags")
	ctx, inst := startInstance(t)
	inst.SetUserClientConfigured(t, true)
	config := loadConfigObject(ctx, t, inst)
	readObject(t, config, "inbox")["user_client_configured"] = false
	readObject(t, config, "heartbeat")["interval_minutes"] = 9

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)

	after := loadConfigObject(ctx, t, inst)
	if readObject(t, after, "inbox")["user_client_configured"] != true || readObject(t, after, "heartbeat")["interval_minutes"] != float64(9) {
		t.Fatalf("inbox %v, heartbeat %v", readObject(t, after, "inbox"), readObject(t, after, "heartbeat"))
	}
}
