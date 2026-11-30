package contracttests

import (
	"encoding/json"
	"net/http"
	"testing"

	"telebrain/contract-tests/harness"
)

// encodeWithoutWatch is the JSON of a configuration without the fields the inbox setup step may change.
func encodeWithoutWatch(t *testing.T, config map[string]any) string {
	t.Helper()
	inbox := readObject(t, config, "inbox")
	for _, key := range []string{"dm_whitelist", "group_whitelist", "advice_enabled"} {
		delete(inbox, key)
	}
	content, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Feature: 收件匣精靈步驟
//
//	Scenario: 存下的白名單不用套用就生效，其他設定不變（setup-wizard: Inbox wizard step）
//	  Given 收件匣啟用、白名單只有一個哨兵聊天的實例
//	  When 白名單外的私訊進來、以精靈步驟的 API 存下該聊天與主動建議、同一聊天再傳一則
//	  Then 只有第二則被收下；沒有待套用的變更；除白名單與主動建議外的設定相同
func Test_SetupInbox_Save_TakesEffectWithoutAnApply(t *testing.T) {
	verifies(t, "setup-wizard", "Inbox wizard step")
	const sentinelChat = int64(222)
	ctx, inst, feed := startInbox(t, []int64{sentinelChat}, nil)
	before := encodeWithoutWatch(t, loadConfigObject(ctx, t, inst))
	// the inbox handles messages one at a time and in order, apart from polling: once the sentinel is stored, the
	// message before it has been handled with the settings of before the save
	feed.Push(harness.ObservedText(1, inboxDMID, false, "存檔前的私訊", false), harness.ObservedText(2, sentinelChat, false, "哨兵訊息", false))
	inst.WaitChatJSONL(t, sentinelChat, 1, eventTimeout)

	saved := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/setup/inbox", map[string]any{
		"dm_whitelist":    []any{map[string]any{"chat_id": inboxDMID, "label": "小美"}},
		"group_whitelist": []any{},
		"advice_enabled":  true,
	}).DecodeObject(t)
	feed.Push(harness.ObservedText(3, inboxDMID, false, "存檔後的私訊", false))

	rows := inst.WaitChatJSONL(t, inboxDMID, 1, eventTimeout)
	if saved["ok"] != true || len(rows) != 1 || rows[0]["text"] != "存檔後的私訊" {
		t.Fatalf("saved %v rows %+v", saved, rows)
	}
	status := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/status", nil).DecodeObject(t)
	config := loadConfigObject(ctx, t, inst)
	inbox := readObject(t, config, "inbox")
	if status["settings_pending_apply"] != false || inbox["advice_enabled"] != true || len(readList(t, inbox, "dm_whitelist")) != 1 {
		t.Fatalf("status %v inbox %v", status, inbox)
	}
	if after := encodeWithoutWatch(t, config); after != before {
		t.Fatalf("other settings changed:\n%s\n%s", before, after)
	}
}
