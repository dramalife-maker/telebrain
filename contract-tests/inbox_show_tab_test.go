package contracttests

import (
	"net/http"
	"testing"
)

// Feature: settings-web-ui — 收件匣頁籤開關
//
//	Scenario: 預設顯示；只改開關存成 false 不標待套用；沒帶欄位保留 false；改別的設定照舊標待套用
//
// spectra-scenario: settings-web-ui / Default shows the tab
// spectra-scenario: settings-web-ui / Hide the tab
func Test_Settings_InboxShowTab_AppliesWithoutRestart(t *testing.T) {
	verifies(t, "settings-web-ui", "Inbox tab visibility")

	ctx, inst := startInstance(t)
	showTab := func() any { return loadConfigObject(ctx, t, inst)["inbox"].(map[string]any)["show_tab"] }
	pending := func() any {
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/status", nil).DecodeObject(t)["settings_pending_apply"]
	}
	save := func(config map[string]any) {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
	}
	if showTab() != true || pending() != false {
		t.Fatalf("at start: show_tab %v, pending %v", showTab(), pending())
	}

	config := loadConfigObject(ctx, t, inst)
	config["inbox"].(map[string]any)["show_tab"] = false
	save(config)
	if showTab() != false || pending() != false {
		t.Fatalf("after hiding: show_tab %v, pending %v", showTab(), pending())
	}

	omitted := loadConfigObject(ctx, t, inst)
	delete(omitted["inbox"].(map[string]any), "show_tab")
	omitted["heartbeat"].(map[string]any)["interval_minutes"] = 45
	save(omitted)
	if showTab() != false || pending() != true {
		t.Fatalf("after another change: show_tab %v, pending %v", showTab(), pending())
	}
}
