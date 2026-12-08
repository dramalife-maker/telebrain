package contracttests

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 同事群組
//
//	Scenario: 同事 @Bot 提問，只讀得到可讀標籤的記憶，答不出來轉問擁有者，擁有者回覆後貼回群組
//	  Given 功能開啟、-300 為可讀「B 專案」的同事群組，另有一筆「A 專案」記憶
//	  When 同事 @Bot，agent 讀記憶並呼叫 ask_owner，擁有者回覆主場通知
//	  Then 工具結果沒有 A 專案的內容，session 只收到帶發問者的訊息，群組收到回覆與「Power 回覆：…」
//
//	對應 openspec coworker-bot: Unanswerable questions go to the owner
func Test_Coworker_AskAndAnswerBack(t *testing.T) {
	verifies(t, "coworker-bot", "Unanswerable questions go to the owner")
	const group, coworker = int64(-300), int64(5)
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"claude-code"}})
	config := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/config", nil).DecodeObject(t)
	cfg := readObject(t, config, "config")
	readObject(t, cfg, "features")["coworker_bot"] = true
	readObject(t, cfg, "brain")["operator_salutation"] = "Power"
	readObject(t, readObject(t, cfg, "chat"), "allowed")["-300"] = map[string]any{
		"user_ids": []int64{coworker}, "require_mention": true,
		"kind": "coworker", "memory_tags": []string{"B 專案"}, "label": "B 專案群",
	}
	if saved := inst.Console.Call(ctx, t, http.MethodPut, "/settings/api/config", cfg); saved.Status != http.StatusOK {
		t.Fatalf("PUT config: HTTP %d %s", saved.Status, saved.Body)
	}
	for tag, content := range map[string]string{"B 專案": "mock 次數是三百", "A 專案": "別的專案的秘密"} {
		inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/memories", map[string]string{"content": content, "tag": tag})
	}
	inst.Restart(ctx, t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{{Match: "[coworker -300", Actions: []harness.Action{
		{Call: &harness.Call{Tool: "memory_list", Args: map[string]any{}}},
		{Call: &harness.Call{Tool: "ask_owner", Args: map[string]any{"question": "mock 要改成三十次嗎？"}}},
		{Reply: "我問問 Power。"},
	}}}})
	inst.Agent.ClearLog(t)

	inst.Bot.SendMention(group, coworker, "mock 次數？")
	inst.Bot.WaitDelivered(t, group, "我問問 Power。", eventTimeout)
	notice := inst.Bot.WaitDelivered(t, inst.ChatID, "❓ B 專案群", eventTimeout)
	inst.Bot.SendTextReply(inst.ChatID, inst.UserID, notice.ResultMessageID, "改成三十次。")
	inst.Bot.WaitDelivered(t, group, "Power 回覆：改成三十次。", eventTimeout)
	inst.Bot.WaitDelivered(t, inst.ChatID, "✅ 已貼回 B 專案群。", eventTimeout)

	listed := inst.Agent.ListToolResults("memory_list")
	if len(listed) != 1 || !strings.Contains(listed[0].Text, "mock 次數") || strings.Contains(listed[0].Text, "秘密") {
		t.Fatalf("memory_list = %+v", listed)
	}
	prompts := inst.Agent.ListPrompts()
	if !slices.EqualFunc(prompts, []string{"[coworker -300 - from "}, strings.HasPrefix) {
		t.Fatalf("prompts = %q", prompts)
	}
	if saved := inst.ListSavedSessions(ctx, t); slices.ContainsFunc(saved, func(one harness.SavedSession) bool { return one.ChatID == "-300" }) {
		t.Fatalf("a coworker session was recorded: %+v", saved)
	}
}
