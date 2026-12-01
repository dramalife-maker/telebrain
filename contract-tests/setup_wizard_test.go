package contracttests

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// wizardDefaultPort is the MCP port of the settings template.
const wizardDefaultPort = 8765

// Feature: 首次啟動自動選 port
//
//	Scenario: 預設 port 被占用時以範圍內下一個可用的 port 啟動（setup-wizard: Default port is taken）
//	  Given 設定模式的實例，8765 被占用
//	  When 以範本的 port 存檔並套用
//	  Then 存下的 port 是 8766–8865 的其中一個，控制台在該 port 以執行模式服務
func Test_SetupWizard_DefaultPortTaken_StartsOnAnotherPort(t *testing.T) {
	verifies(t, "setup-wizard", "Free MCP port on first start")
	// 監聽失敗代表 8765 已經被別的程式占用，同樣符合前提
	if holder, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(wizardDefaultPort))); err == nil {
		t.Cleanup(func() { _ = holder.Close() })
	}
	ctx, inst := startWith(t, harness.Options{SetupOnly: true})
	config := loadConfigObject(ctx, t, inst)
	inst.FillConfig(config)
	config["mcp"].(map[string]any)["port"] = wizardDefaultPort

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
	stored := loadConfigObject(ctx, t, inst)
	port := int(readNumber(t, readObject(t, stored, "mcp"), "port"))
	applied := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/apply", nil).DecodeObject(t)

	if port <= wizardDefaultPort || port > 8865 || applied["ok"] != true {
		t.Fatalf("stored port %d, apply %v", port, applied)
	}
	running := &harness.Console{Base: "http://127.0.0.1:" + strconv.Itoa(port)}
	harness.Eventually(t, 45*time.Second, "running mode on the stored port", func() bool {
		status, err := running.GetStatus(ctx)
		return err == nil && status["mode"] == "running" && status["occupied_port"] == nil
	})
}

// Feature: 下一步清單的伺服器狀態
//
//	Scenario: 大腦回覆與失敗反映在清單狀態並發出 onboarding 事件（setup-wizard: First reply checks the item；Brain not logged in）
//	  Given 執行中且大腦還沒回覆過的實例
//	  When 大腦回覆一則訊息、下一則回合失敗，然後重啟
//	  Then brain_replied 變 true 並收到 onboarding 事件；失敗原因出現在 brain_failure；重啟後仍是回覆過、沒有失敗原因
func Test_SetupWizard_Onboarding_FollowsTheBrainTurns(t *testing.T) {
	verifies(t, "setup-wizard", "Completion view and next steps checklist")
	ctx, inst := startInstance(t)
	read := func() map[string]any {
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/onboarding", nil).DecodeObject(t)
	}
	before := read()
	if before["running"] != true || before["brain_replied"] != false || before["brain_failure"] != nil || before["brain_profile"] != "claude-code" || before["inbox_connected"] != false || before["project_count"] != float64(0) {
		t.Fatalf("before any turn: %v", before)
	}
	stream := inst.Console.Subscribe(ctx, t)
	stream.WaitName(t, "onboarding", eventTimeout)

	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
		{Match: "清單失敗", Actions: []harness.Action{{Fail: "authentication required"}}},
		{Match: "清單成功", Actions: []harness.Action{{Reply: "清單回覆"}}},
	}})
	inst.Bot.SendText(inst.ChatID, inst.UserID, "清單成功")
	inst.Bot.WaitDelivered(t, inst.ChatID, "清單回覆", eventTimeout)
	stream.WaitName(t, "onboarding", eventTimeout)
	harness.Eventually(t, eventTimeout, "the reply on the checklist", func() bool { return read()["brain_replied"] == true })

	inst.Bot.SendText(inst.ChatID, inst.UserID, "清單失敗")
	harness.Eventually(t, eventTimeout, "the failure on the checklist", func() bool {
		reason, _ := read()["brain_failure"].(string)
		return strings.Contains(reason, "authentication required")
	})
	stream.WaitName(t, "onboarding", eventTimeout)

	inst.Restart(ctx, t)

	after := read()
	if after["brain_replied"] != true || after["brain_failure"] != nil {
		t.Fatalf("after a restart: %v", after)
	}
}

// Feature: 收起下一步清單
//
//	Scenario: 收起狀態存在伺服器：發出 onboarding 事件，之後存設定與重啟仍保留（setup-wizard: Saving settings keeps the dismissal；Dismissal is shared across browsers）
//	  Given 執行中且清單未收起的實例，開著事件串流
//	  When POST /api/onboarding/dismiss 兩次，改設定存檔，然後重啟
//	  Then 兩次都 200；收到 onboarding 事件；dismissed 一直是 true，改過的設定有存進去
func Test_SetupWizard_Onboarding_DismissalIsStoredOnTheServer(t *testing.T) {
	verifies(t, "setup-wizard", "Completion view and next steps checklist")
	ctx, inst := startInstance(t)
	read := func() any {
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/onboarding", nil).DecodeObject(t)["dismissed"]
	}
	if before := read(); before != false {
		t.Fatalf("dismissed before dismissing: %v", before)
	}
	stream := inst.Console.Subscribe(ctx, t)
	stream.WaitName(t, "onboarding", eventTimeout)

	for range 2 {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/onboarding/dismiss", nil)
	}
	stream.WaitName(t, "onboarding", eventTimeout)
	dismissed := read()

	config := loadConfigObject(ctx, t, inst)
	readObject(t, config, "scheduler")["poll_interval_seconds"] = 45
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
	saved := read()
	interval := readNumber(t, readObject(t, loadConfigObject(ctx, t, inst), "scheduler"), "poll_interval_seconds")
	inst.Restart(ctx, t)
	restarted := read()

	if dismissed != true || saved != true || restarted != true || interval != 45 {
		t.Fatalf("dismissed %v, after a save %v (interval %v), after a restart %v", dismissed, saved, interval, restarted)
	}
}

// Feature: 收起下一步清單
//
//	Scenario: 還沒完成設定時回報未收起，收起被拒且不建立設定
//	  Given 設定模式、沒有存過設定的實例
//	  When GET /api/onboarding，再 POST /api/onboarding/dismiss
//	  Then dismissed 一直是 false；收起回 409；設定仍是範本
func Test_SetupWizard_Onboarding_DismissalNeedsStoredSettings(t *testing.T) {
	verifies(t, "setup-wizard", "Completion view and next steps checklist")
	ctx, inst := startWith(t, harness.Options{SetupOnly: true})
	read := func() any {
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/onboarding", nil).DecodeObject(t)["dismissed"]
	}

	before := read()
	refused := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/api/onboarding/dismiss", nil).DecodeObject(t)
	after := read()
	source := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)["source"]

	if before != false || after != false || refused["error"] != "尚未完成設定" || source != "template" {
		t.Fatalf("before %v, refusal %v, after %v, source %v", before, refused, after, source)
	}
}
