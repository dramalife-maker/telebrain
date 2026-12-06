package contracttests

import (
	"net/http"
	"testing"
)

// Feature: advice-auto-ask — the switch and the per-chat permission are stored and read back
// spectra-scenario: advice-auto-ask / Automatic asking is opt-in per feature and per chat
func Test_Settings_AdviceAutoAsk_IsOffByDefaultAndStoredPerChat(t *testing.T) {
	ctx, inst, _ := startInbox(t, nil, []int64{inboxGroupID})
	config := loadConfigObject(ctx, t, inst)
	features, _ := config["features"].(map[string]any)
	inbox, _ := config["inbox"].(map[string]any)
	groups, _ := inbox["group_whitelist"].([]any)
	if features["advice_auto_ask"] != false || len(groups) != 1 || groups[0].(map[string]any)["allow_auto_ask"] != nil {
		t.Fatalf("defaults: features %v, groups %v", features, groups)
	}

	features["advice_auto_ask"] = true
	inbox["group_whitelist"] = []any{map[string]any{"chat_id": float64(inboxGroupID), "allow_auto_ask": true}}
	putInboxConfig(ctx, t, inst, config, http.StatusOK)

	stored := loadConfigObject(ctx, t, inst)
	storedFeatures, _ := stored["features"].(map[string]any)
	storedInbox, _ := stored["inbox"].(map[string]any)
	storedGroups, _ := storedInbox["group_whitelist"].([]any)
	if storedFeatures["advice_auto_ask"] != true || len(storedGroups) != 1 || storedGroups[0].(map[string]any)["allow_auto_ask"] != true {
		t.Fatalf("stored: features %v, groups %v", storedFeatures, storedGroups)
	}

	body := map[string]any{"dm_whitelist": []any{}, "group_whitelist": []any{map[string]any{"chat_id": float64(inboxGroupID)}}, "advice_enabled": false}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/setup/inbox", body)
	kept := loadConfigObject(ctx, t, inst)
	keptInbox, _ := kept["inbox"].(map[string]any)
	keptGroups, _ := keptInbox["group_whitelist"].([]any)
	if len(keptGroups) != 1 || keptGroups[0].(map[string]any)["allow_auto_ask"] != true {
		t.Fatalf("a setup save that does not carry the permission must keep it: %v", keptGroups)
	}
}
