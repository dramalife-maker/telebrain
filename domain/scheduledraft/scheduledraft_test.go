package scheduledraft_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/domain/scheduledraft"
)

const weekly = `{"title":"週報","kind":"static","prompt":"寫週報","is_recurring":true,"cron":"0 9 * * 1","sphere":"work","chat_id":"-100","agent_type":null}`

// Feature: 排程草稿
//
//	Scenario: 從 agent 的回答取出第一個可解析的 JSON 物件：前後有文字、前面有不是 JSON 的大括號、字串裡有大括號都能讀（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 三種夾帶文字的回答
//	  When 解析
//	  Then 都得到標題「週報」的草稿，欄位與型別正確；agent_type 為 null 時是 nil
func Test_Parse_FindsTheFirstJSONObject(t *testing.T) {
	answers := map[string]string{
		"surrounding text":   "整理如下： " + weekly + " 完成",
		"unrelated braces":   "前言 {不是 JSON} 結果： " + weekly,
		"braces in a string": strings.Replace(weekly, `"寫週報"`, `"寫 {週報} \"好\""`, 1),
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			draft, err := scheduledraft.Parse(answer)

			if err != nil || draft.Title != "週報" || draft.Kind != "static" || !draft.IsRecurring || draft.Cron != "0 9 * * 1" || draft.Sphere != "work" || draft.ChatID != "-100" || draft.AgentType != nil {
				t.Fatalf("draft %+v, err %v", draft, err)
			}
		})
	}
}

// Feature: 排程草稿
//
//	Scenario: agent 自己說無法整理、輸出不完整、缺欄位或欄位型別錯，都是 DeclinedError 並帶原因（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 各種不能用的回答
//	  When 解析
//	  Then 原因分別是 agent 寫的原因、沒有完整 JSON、沒有可解析的 JSON、缺少欄位 title、缺少 agent_type、欄位 agent_type 格式錯誤、缺少 is_recurring
func Test_Parse_DeclinesAnUnusableAnswer(t *testing.T) {
	tests := []struct {
		name, answer, reason string
	}{
		{"agent declines", `{"error":"看不出時間"}`, "看不出時間"},
		{"no object", "沒有物件", "輸出沒有完整 JSON 物件"},
		{"unclosed object", `{"title":"x"`, "輸出沒有完整 JSON 物件"},
		{"unreadable object", `{title: x}`, "輸出沒有可解析的 JSON 物件"},
		{"missing title", `{"kind":"static"}`, "缺少欄位 title"},
		{"missing agent type", strings.Replace(weekly, `,"agent_type":null`, "", 1), "缺少欄位 agent_type"},
		{"agent type of the wrong type", strings.Replace(weekly, `"agent_type":null`, `"agent_type":5`, 1), "欄位 agent_type 格式錯誤"},
		{"missing recurring flag", strings.Replace(weekly, `"is_recurring":true,`, "", 1), "缺少欄位 is_recurring"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := scheduledraft.Parse(testCase.answer)

			var declined *scheduledraft.DeclinedError
			if !errors.As(err, &declined) || declined.Reason != testCase.reason {
				t.Fatalf("err = %v, want %q", err, testCase.reason)
			}
		})
	}
}

// Feature: 排程草稿
//
//	Scenario: 提示帶上本地時間、時區、允許聊天、主場、agent 與使用者描述，不提專案，開頭是固定的整理指示（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 兩個允許聊天、主場話題 55、兩個 agent
//	  When 組提示，再組一份沒有主場話題的
//	  Then 欄位依固定順序，沒有專案與 project；沒有主場話題時寫 null
func Test_BuildPrompt(t *testing.T) {
	thread := "55"
	context := scheduledraft.Context{
		LocalNow: "2026-11-23 09:00", Timezone: "Asia/Taipei",
		AllowedChats: []scheduledraft.ChatLabel{{ID: "-100", Label: "工作群"}, {ID: "1001", Label: ""}},
		HomeChatID:   "-100", HomeThreadID: &thread, Agents: []string{"fake", "other"}, BrainAgent: "fake",
	}

	prompt := scheduledraft.BuildPrompt("每週一早上 9 點提醒我寫週報", context)
	bare := scheduledraft.BuildPrompt("x", scheduledraft.Context{})

	for _, want := range []string{
		"請將使用者描述整理成一個排程，只輸出單一 JSON 物件。",
		"目前本地時間：2026-11-23 09:00\n時區：Asia/Taipei\n允許聊天（id: label）：\n-100: 工作群\n1001: \n主場 chat：-100\n主場 thread：55\n啟用 agent：fake, other\n大腦 agent：fake\n未指名聊天時用主場",
		"使用者描述：\n每週一早上 9 點提醒我寫週報",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "專案") || strings.Contains(prompt, "project") {
		t.Errorf("prompt names a project:\n%s", prompt)
	}
	if !strings.HasPrefix(prompt, "請將使用者描述整理成一個排程") || !strings.Contains(bare, "主場 thread：null") {
		t.Fatalf("prompt head or null thread: %q", bare)
	}
}

// Feature: 排程草稿
//
//	Scenario: 提示說明一次性排程的時間放在 cron、is_recurring 為 false，並各給重複與一次性的輸出範例；agent 指令要寫成不靠對話也懂的完整指令
//	  Given 一句描述
//	  When 組提示
//	  Then 有一次性的規則與兩個輸出範例，也有 agent 指令要自足的規則
//
// spectra-scenario: schedule-management / One-time schedule puts its time in cron
// spectra-scenario: schedule-management / Agent instruction stands alone
func Test_BuildPrompt_ExplainsOneTimeAndSelfContainedInstructions(t *testing.T) {
	prompt := scheduledraft.BuildPrompt("下週一下午兩點提醒我交報告", scheduledraft.Context{LocalNow: "2026-12-12 14:00"})

	for _, want := range []string{
		"一次性的排程：is_recurring 為 false，cron 欄位填本地時間 YYYY-MM-DD HH:MM。",
		`輸出格式（重複）：{"title":"…","kind":"static|agent","prompt":"…","is_recurring":true,"cron":"0 9 * * 1"`,
		`輸出格式（一次性）：{"title":"…","kind":"static|agent","prompt":"…","is_recurring":false,"cron":"YYYY-MM-DD HH:MM"`,
		"agent 的指令會在之後執行，那時沒有這段對話，也沒有人可以問",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}
