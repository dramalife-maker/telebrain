package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// buildPingPongScript makes the fake agent answer any prompt containing
// "ping" by calling send_message with text "pong".
func buildPingPongScript() harness.Script {
	return harness.Script{Rules: []harness.Rule{{
		Match: "ping",
		Actions: []harness.Action{
			{Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "pong"}}},
		},
	}}}
}

// Feature: Telegram 對話往返
//
//	Scenario: 允許名單內使用者的訊息送到 agent，回覆回到同一個 chat
//	  Given 運作中的實例、假 agent 腳本「ping → send_message pong」
//	  When 允許的使用者經假 Bot API 送出 ping
//	  Then 假 agent 收到以 chat 標籤起頭、含 ping 的 prompt，假 Bot API 收到 pong 送到同一個 chat
//
//	對應 openspec chat-allowlist: Inbound allowlist is chat, user, and optional thread；
//	contract-tests: Fake external services（Fake agent calls an MCP tool）
func Test_Telegram_RoundTrip_AllowedUser(t *testing.T) {
	verifies(t, "chat-allowlist", "Inbound allowlist is chat, user, and optional thread")
	verifies(t, "contract-tests", "Fake external services")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, buildPingPongScript())

	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping")

	prompt := inst.Agent.WaitPrompt(t, "ping", eventTimeout)
	if wantTag := "[chat_id=1001"; !strings.HasPrefix(prompt, wantTag) {
		t.Fatalf("prompt does not start with the chat tag %q:\n%s", wantTag, prompt)
	}
	inst.Bot.WaitDelivered(t, inst.ChatID, "pong", eventTimeout)
	if results := inst.Agent.ListToolResults("send_message"); len(results) != 1 || results[0].IsError {
		t.Fatalf("send_message results: %v", results)
	}
}

// Feature: Telegram 允許名單
//
//	Scenario: 名單外的 chat 或使用者被忽略
//	  Given 運作中的實例、假 agent 腳本「ping → send_message pong」
//	  When 名單外 chat、名單內 chat 的名單外使用者各送一則含 ping 的訊息，之後允許的使用者再送一則
//	  Then 只有允許使用者的訊息到達 agent，bot 沒有對名單外 chat 發出任何請求
//
//	對應 openspec chat-allowlist: Inbound allowlist is chat, user, and optional thread；
//	contract-tests: First scenario batch（Disallowed user is ignored）
func Test_Telegram_Allowlist_IgnoresDisallowedSenders(t *testing.T) {
	verifies(t, "chat-allowlist", "Inbound allowlist is chat, user, and optional thread")
	verifies(t, "contract-tests", "First scenario batch")
	_, inst := startInstance(t)
	inst.Agent.SetScript(t, buildPingPongScript())
	const disallowedChatID, disallowedChatUserID, disallowedUserID = int64(2002), int64(2002), int64(3003)

	inst.Bot.SendText(disallowedChatID, disallowedChatUserID, "ping from a chat outside the allowlist")
	inst.Bot.SendText(inst.ChatID, disallowedUserID, "ping from a user outside the allowlist")
	inst.Bot.SendText(inst.ChatID, inst.UserID, "ping from the allowed user")
	inst.Bot.WaitDelivered(t, inst.ChatID, "pong", eventTimeout)

	for _, prompt := range inst.Agent.ListPrompts() {
		if strings.Contains(prompt, "outside the allowlist") {
			t.Fatalf("agent received a disallowed message:\n%s", prompt)
		}
	}
	if requests := inst.Bot.ListRequestsTo(disallowedChatID); len(requests) != 0 {
		t.Fatalf("bot contacted the disallowed chat: %v", requests)
	}
	if results := inst.Agent.ListToolResults("send_message"); len(results) != 1 {
		t.Fatalf("send_message called %d times, want 1", len(results))
	}
}
