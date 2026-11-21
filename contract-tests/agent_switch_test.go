package contracttests

import (
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

const agentSwitchedPrefix = "已切換到 agent "

// Feature: /agent 切換
//
//	Scenario: 切換到另一個已啟用的 agent，並帶著摘要
//	  Given 兩個 agent a1、a2，主聊天活在 a1，假 agent 以「上次在談報價」回應摘要請求
//	  When 管理員送 /agent a2，再送一則訊息
//	  Then 回覆已切換；新 session 的脈絡含「上次在談報價」
//
//	對應 openspec switch-agent: /agent switches…、Successful /agent summarizes…；
//	session-reset-summary: Agent switch summarizes…、Agent-switch rebuilt sessions receive the stored summary
func Test_AgentSwitch_SummarizesAndInjects(t *testing.T) {
	verifies(t, "switch-agent", "/agent switches the current chat or topic session to a named enabled agent")
	verifies(t, "switch-agent", "Successful /agent summarizes the live session then injects the stored summary")
	verifies(t, "session-reset-summary", "Agent switch summarizes any live session key before close")
	verifies(t, "session-reset-summary", "Agent-switch rebuilt sessions receive the stored summary")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"a1", "a2"}})
	inst.Agent.SetScript(t, summaryScript("上次在談報價"))
	converse(t, inst, 0, "ping")

	reply := commandReply(t, inst, 0, "/agent a2")
	if !strings.Contains(reply, agentSwitchedPrefix+"a2") {
		t.Fatalf("switch reply = %q", reply)
	}
	if summary, ok := savedSummary(ctx, t, inst, 0); !ok || summary != "上次在談報價" {
		t.Fatalf("saved summary = %q (%v)", summary, ok)
	}

	converse(t, inst, 0, "ping after switch")
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) < 2 {
		t.Fatalf("sessions = %d, want at least old+new", len(sessions))
	}
	fresh := waitSessionPrompts(t, inst, len(sessions)-1, 1)
	if !containsAny(fresh, summaryInjectPrefix+"上次在談報價") {
		t.Fatalf("new session prompts = %q, want summary injection", fresh)
	}
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ThreadID == nil && saved.ChatID == itoa(inst.ChatID) && saved.Agent != "a2" {
			t.Fatalf("persisted agent = %q, want a2", saved.Agent)
		}
	}
}

// Feature: /agent 無效名稱
//
//	Scenario: 名稱錯誤或缺少時不改 session
//	  Given 活著的主聊天 session（agent a1）
//	  When 送 /agent nope 與 /agent
//	  Then 回覆用法、session 仍是 a1、沒有多開 session
//
//	對應 openspec switch-agent: Invalid or missing /agent name is rejected without mutating the session
func Test_AgentSwitch_InvalidName_DoesNotMutate(t *testing.T) {
	verifies(t, "switch-agent", "Invalid or missing /agent name is rejected without mutating the session")
	ctx, inst := startWith(t, harness.Options{AgentNames: []string{"a1", "a2"}})
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	before := len(inst.Agent.ListPromptedSessions())

	for _, command := range []string{"/agent nope", "/agent"} {
		reply := commandReply(t, inst, 0, command)
		if !strings.Contains(reply, "用法：/agent") || !strings.Contains(reply, "a1") {
			t.Fatalf("%s reply = %q", command, reply)
		}
	}

	if len(inst.Agent.ListPromptedSessions()) != before {
		t.Fatalf("prompted sessions changed after invalid /agent")
	}
	for _, saved := range inst.ListSavedSessions(ctx, t) {
		if saved.ThreadID == nil && saved.ChatID == itoa(inst.ChatID) && saved.Agent != "a1" {
			t.Fatalf("persisted agent = %q, want a1", saved.Agent)
		}
	}
	if containsAny(inst.Agent.ListPrompts(), summaryMarker) {
		t.Fatalf("invalid /agent must not summarize: %v", inst.Agent.ListPrompts())
	}
}
