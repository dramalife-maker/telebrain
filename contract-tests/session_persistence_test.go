package contracttests

import (
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

// Feature: session 被動 resume
//
//	Scenario: 重啟後兩秒內不 resume；下一則訊息才 resume，且不重送 briefing
//	  Given 主聊天已交換一則訊息，執行檔在同一資料庫上重啟
//	  When 啟動後兩秒內沒有訊息
//	  Then 假 agent 沒有收到 session/resume；下一則訊息才 resume 原 session id，且該 session 沒有新的開場說明
//
//	對應 openspec session-persistence: Sessions resume passively, not eagerly on startup
func Test_Restart_ResumesOnlyOnDemand(t *testing.T) {
	verifies(t, "session-persistence", "Sessions resume passively, not eagerly on startup")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 1 {
		t.Fatalf("sessions before restart = %d", len(sessions))
	}
	storedID := sessions[0].ID

	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)
	time.Sleep(2 * time.Second)
	if resumes := inst.Agent.ListResumes(); len(resumes) != 0 {
		t.Fatalf("eager resume after startup: %v", resumes)
	}

	converse(t, inst, 0, "ping again")
	resumes := inst.Agent.ListResumes()
	if len(resumes) != 1 || resumes[0] != storedID {
		t.Fatalf("resumes = %v, want [%s]", resumes, storedID)
	}
	for _, session := range inst.Agent.ListPromptedSessions() {
		if session.ID != storedID {
			continue
		}
		if containsAny(session.Prompts, briefingMarker) {
			t.Fatalf("resumed session received a new briefing: %q", session.Prompts)
		}
		if !containsAny(session.Prompts, "ping again") {
			t.Fatalf("resumed session prompts = %q", session.Prompts)
		}
	}
}

// Feature: resume 失敗改開新 session
//
//	Scenario: resume 失敗時靜默開新 session 並回答訊息
//	  Given 已有 session 紀錄，假 agent 拒絕 resume
//	  When 重啟後送來一則訊息
//	  Then 新 session 收到開場說明並回答；Bot 沒有「先前脈絡遺失」之類的訊息
//
//	對應 openspec session-persistence: A failed resume falls back to opening a fresh session silently
func Test_FailedResume_OpensFreshSessionSilently(t *testing.T) {
	verifies(t, "session-persistence", "A failed resume falls back to opening a fresh session silently")
	ctx, inst := startInstance(t)
	inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{pingRule()}})
	converse(t, inst, 0, "ping")
	inst.Agent.SetScript(t, harness.Script{
		ResumeFail: "session gone",
		Rules:      []harness.Rule{pingRule()},
	})
	inst.Agent.ClearLog(t)
	inst.Restart(ctx, t)

	converse(t, inst, 0, "ping after failed resume")

	if resumes := inst.Agent.ListResumes(); len(resumes) != 1 {
		t.Fatalf("resumes = %v, want one failed attempt", resumes)
	}
	sessions := inst.Agent.ListPromptedSessions()
	if len(sessions) != 1 {
		t.Fatalf("prompted sessions = %d, want 1 fresh session", len(sessions))
	}
	prompts := sessions[0].Prompts
	if !containsAny(prompts, briefingMarker) || !containsAny(prompts, "ping after failed resume") {
		t.Fatalf("fresh session prompts = %q", prompts)
	}
	for _, request := range inst.Bot.ListDelivered(inst.ChatID) {
		text := request.Text()
		lower := strings.ToLower(text)
		if strings.Contains(text, "遺失") || strings.Contains(text, "失去") ||
			strings.Contains(lower, "lost") || strings.Contains(lower, "context") {
			t.Fatalf("user saw a context-lost notice: %q", text)
		}
	}
}
