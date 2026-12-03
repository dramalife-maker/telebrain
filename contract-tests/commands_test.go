package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 斜線指令僅限管理員
//
//	Scenario: 名單內的非管理員下指令被靜默忽略，一般對話不受影響
//	  Given 運作中的實例，聊天室允許管理員與另一位使用者，假 agent 腳本「ping → send_message pong」
//	  When 非管理員送出 /help、/reset、/remember list，再送一則一般訊息 ping；管理員接著送 /help
//	  Then 沒有任何指令回覆給非管理員、指令文字沒有轉給 agent、沒有重載 session；非管理員的一般訊息仍到達 agent 並收到回覆；管理員的 /help 有回覆
//
//	對應 openspec chat-allowlist: Only the configured admin can trigger slash commands
func Test_SlashCommands_AdminOnly_IgnoreNonAdmin(t *testing.T) {
	verifies(t, "chat-allowlist", "Only the configured admin can trigger slash commands")
	_, inst := startWith(t, harness.Options{OtherUserIDs: []int64{otherUserID}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})

	for _, command := range []string{"/help", "/reset", "/remember list", "/task 到某專案做事"} {
		say(inst, otherUserID, 0, command)
	}
	say(inst, otherUserID, 0, "ping from the other user")
	inst.Bot.WaitDelivered(t, inst.ChatID, "pong", eventTimeout)
	say(inst, inst.UserID, 0, "/help")
	inst.Bot.WaitDelivered(t, inst.ChatID, helpMarker, eventTimeout)

	if got := countDelivered(inst, helpMarker); got != 1 {
		t.Fatalf("help replies = %d, want 1 (only the admin's)", got)
	}
	for _, request := range inst.Bot.ListDelivered(inst.ChatID) {
		if strings.Contains(request.Text(), reloadedReply) || strings.Contains(request.Text(), "目前沒有長期記憶") {
			t.Fatalf("the bot answered a non-admin command: %q", request.Text())
		}
	}
	prompts := inst.Agent.ListPrompts()
	for _, command := range []string{"/help", "/reset", "/remember list", "/task 到某專案做事"} {
		if containsAny(prompts, "\n"+command) {
			t.Fatalf("agent received the command %q: %v", command, prompts)
		}
	}
	if sessions := inst.Agent.ListPromptedSessions(); len(sessions) != 1 {
		t.Fatalf("agent sessions = %d, want 1 (no reload)", len(sessions))
	}
	if !containsAny(prompts, "ping from the other user") {
		t.Fatalf("the non-admin's ordinary message did not reach the agent: %v", prompts)
	}
}

// Feature: 斜線指令僅限管理員
//
//	Scenario: 管理員的指令照常處理
//	  Given 運作中的實例
//	  When 管理員送出 /help
//	  Then 回覆指令說明，且指令文字沒有轉給 agent
//
//	對應 openspec chat-allowlist: Only the configured admin can trigger slash commands
func Test_SlashCommands_AdminCanUse(t *testing.T) {
	verifies(t, "chat-allowlist", "Only the configured admin can trigger slash commands")
	_, inst := startInstance(t)

	reply := commandReply(t, inst, 0, "/help")

	if !strings.Contains(reply, helpMarker) {
		t.Fatalf("reply = %q", reply)
	}
	if prompts := inst.Agent.ListPrompts(); len(prompts) != 0 {
		t.Fatalf("agent prompts = %v, want none", prompts)
	}
}

// Feature: 指令說明
//
//	Scenario: /help 與 /start 列出 /reset 與 /remember
//	  Given 運作中的實例
//	  When 管理員送出 /help 與 /start
//	  Then 兩者都提到 /reset 與它重載目前 chat/thread 的 session，也提到 /remember 與 --global
//
//	對應 openspec brain-session-reload: Help lists the reset command；
//	explicit-long-term-memory: User can manage memories via /remember
func Test_Help_ListsResetAndRemember(t *testing.T) {
	verifies(t, "brain-session-reload", "Help lists the reset command")
	verifies(t, "explicit-long-term-memory", "User can manage memories via /remember")
	_, inst := startInstance(t)

	for _, command := range []string{"/help", "/start"} {
		reply := commandReply(t, inst, 0, command)

		for _, want := range []string{"/reset", "重載目前 chat/thread 對應的 session", "/remember add [--global]", "/remember list", "/remember update", "/remember remove"} {
			if !strings.Contains(reply, want) {
				t.Fatalf("%s reply lacks %q:\n%s", command, want, reply)
			}
		}
	}
}

// Feature: 重載大腦 session
//
//	Scenario: /reset 關閉舊 session、開新 session 並送出開場說明
//	  Given 主聊天已有一個 session（聊過 ping）
//	  When 管理員送出 /reset，再送一則 ping
//	  Then 回覆「助理 session 已重載。」；指令文字沒有轉給 agent；agent 開了第二個 session，先收到開場說明、再收到使用者訊息；session 紀錄指向新的 session
//
//	對應 openspec brain-session-reload: User can force-reload the brain session via slash command
func Test_Reset_ReloadsSession_WithFreshBriefing(t *testing.T) {
	verifies(t, "brain-session-reload", "User can force-reload the brain session via slash command")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")

	reply := commandReply(t, inst, 0, "/reset")
	converse(t, inst, 0, "ping again")

	if reply != reloadedReply {
		t.Fatalf("reply = %q, want %q", reply, reloadedReply)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 2 {
		t.Fatalf("agent sessions = %d, want 2: %+v", len(sessions), sessions)
	}
	second := withoutAccessNote(t, waitSessionPrompts(t, inst, 1, 3))
	if !strings.Contains(second[0], briefingMarker) || !strings.HasSuffix(second[len(second)-1], "ping again") {
		t.Fatalf("new session prompts = %q", second)
	}
	if containsAny(inst.Agent.ListPrompts(), "\n/reset") {
		t.Fatalf("the command was forwarded to the agent: %v", inst.Agent.ListPrompts())
	}
	saved := inst.ListSavedSessions(ctx, t)
	if len(saved) != 1 || saved[0].ACPSessionID != sessions[1].ID {
		t.Fatalf("saved sessions = %+v, want one row for %s", saved, sessions[1].ID)
	}
}
