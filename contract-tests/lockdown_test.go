package contracttests

import (
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 外部 AI 緊急暫停指令
//
//	Scenario: 只有管理員的 /lockdown 暫停外部 AI
//	  Given 運作中的實例，控制台建立了一個外部 AI
//	  When 非管理員送 /lockdown，再由管理員送兩次
//	  Then 管理員第一次回覆暫停 1 個（非管理員的沒有生效），第二次回覆沒有使用中的；清單上該 AI 停用並帶暫停時間
//
//	對應 openspec external-ai-lockdown: Lockdown command pauses every active external AI
func Test_SlashCommands_Lockdown_PausesTheExternalAIs(t *testing.T) {
	verifies(t, "external-ai-lockdown", "Lockdown command pauses every active external AI")
	ctx, inst := startWith(t, harness.Options{OtherUserIDs: []int64{otherUserID}})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/settings/api/mcp-clients", map[string]any{"name": "claude", "tools": []string{"datetime_now"}})

	say(inst, otherUserID, 0, "/lockdown")
	first := commandReply(t, inst, 0, "/lockdown")
	second := commandReply(t, inst, 0, "/lockdown")

	if !strings.HasPrefix(first, "已暫停 1 個外部 AI") || second != "目前沒有使用中的外部 AI。" {
		t.Fatalf("replies %q then %q", first, second)
	}
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/settings/api/mcp-clients", nil).DecodeObject(t)
	client, _ := listed["clients"].([]any)[0].(map[string]any)
	if client["enabled"] != false || client["lockdown_at"] == nil {
		t.Fatalf("client %v", client)
	}
}
