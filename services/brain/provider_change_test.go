package brain_test

import (
	"strings"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

// withProviders puts the agent fake on provider 2 and cursor on provider 3.
func withProviders(options *brainOptions) {
	options.Agents = map[string]settingsdomain.AgentConfig{
		"fake":   {Enabled: true, GoodAt: "測試", ProviderID: 2},
		"cursor": {Enabled: true, ProviderID: 3},
	}
}

// Feature: 改帳號資料夾後的對話
//
//	Scenario: Main conversation continues from a summary（claude-account-dir: Changing an account folder starts its conversations again）
//	  Given 用 Provider 2 的主聊天與話題 11 各有一個 session，用 Provider 3 的話題 12 也有一個
//	  When Provider 2 的帳號資料夾改變，結束它的 session
//	  Then 主聊天先收到摘要請求再關閉、話題 11 關閉；話題 12 不動；紀錄不再帶 agent session id；下一則主聊天訊息開新 session 並收到摘要
//
// spectra-scenario: settings-sqlite-store / Changing an account folder starts its conversations again / Main conversation continues from a summary
func Test_Brain_EndProviderSessions_ContinuesFromSummary(t *testing.T) {
	fixture := newFixture(t, withProviders)
	fixture.answerSummary("上次在談報價")
	topic, other := "11", "12"
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &other))
	fixture.brain.SwitchAgent(t.Context(), "1001", &other, "cursor")
	opened := fixture.backend.opened

	fixture.brain.EndProviderSessions(t.Context(), map[int64]bool{2: true})

	main, closedTopic := fixture.backend.sessions[0], fixture.backend.sessions[1]
	mainPrompts := promptsOf(fixture, 0)
	if !strings.HasPrefix(mainPrompts[len(mainPrompts)-1], summaryRequestMarker) || !main.closed || !closedTopic.closed {
		t.Fatalf("main prompts %q closed %v, topic closed %v", mainPrompts, main.closed, closedTopic.closed)
	}
	if kept := fixture.backend.sessions[len(fixture.backend.sessions)-1]; kept.closed {
		t.Fatal("the session of the other provider was ended")
	}
	if got := fixture.storedSummary(t, nil); got != "上次在談報價" {
		t.Fatalf("stored summary = %q", got)
	}
	for _, thread := range []*string{nil, &topic} {
		record, _ := fixture.sessions.Get(t.Context(), "1001", thread)
		if record == nil || record.AgentSessionID != "" {
			t.Fatalf("record = %+v", record)
		}
	}
	if fixture.backend.opened != opened {
		t.Fatalf("a session was opened before the next message: %d", fixture.backend.opened)
	}

	_ = fixture.brain.Handle(t.Context(), message("ping again"))

	if fixture.backend.opened != opened+1 || len(fixture.backend.resumed) != 0 {
		t.Fatalf("opened %d resumed %v", fixture.backend.opened, fixture.backend.resumed)
	}
	fresh := strings.Join(promptsOf(fixture, len(fixture.backend.sessions)-1), "\n")
	if !strings.Contains(fresh, summaryInjection+"上次在談報價") {
		t.Fatalf("new session prompts %q", fresh)
	}
}
