package contracttests

import (
	"strconv"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: model 的輸入檢查
//
//	Scenario: 大腦用 MCP 建立排程時，agent_model 藏指令就被拒絕（go-agent-backends: Agent model and effort values are validated on input）
//	  Given 執行中的實例與大腦的 MCP 連線
//	  When schedule_add 帶 agent_model x&calc，再帶合法的模型 ID
//	  Then 前者回錯誤並提到 agent_model，排程清單沒有它；後者建立成功
//
// spectra-scenario: go-agent-backends / Brain schedules with an injected model
func Test_Schedule_AddRefusesAnUnsafeAgentModel(t *testing.T) {
	ctx, inst := startWith(t, harness.Options{})
	client := inst.NewMCPClient(ctx, t)
	arguments := func(title, model string) map[string]any {
		return map[string]any{
			"title": title, "kind": "agent", "prompt": "p", "cron": "0 9 * * *", "is_recurring": true, "sphere": "work",
			"chat_id": strconv.FormatInt(inst.ChatID, 10), "agent_type": "fake", "agent_model": model,
		}
	}

	refused := inst.CallTool(ctx, t, client, "schedule_add", arguments("injected-model", "x&calc"))
	accepted := inst.CallTool(ctx, t, client, "schedule_add", arguments("plain-model", "claude-opus-4-1[1m]"))
	listed := inst.CallTool(ctx, t, client, "schedule_list", nil)

	if !strings.Contains(refused, "錯誤") || !strings.Contains(refused, "agent_model") {
		t.Fatalf("refused = %q", refused)
	}
	if strings.Contains(listed, "injected-model") || !strings.Contains(listed, "plain-model") {
		t.Fatalf("accepted %q, listed %q", accepted, listed)
	}
}
