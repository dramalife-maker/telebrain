package brain_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/agent"
	heartbeatdomain "telebrain/domain/heartbeat"
	"telebrain/domain/memory"
)

// Feature: AI 用量日誌
//
//	Scenario: brain 送給既有 session 的每一種回合都指定工作種類（ai-run-log: Every AI turn writes one usage log line / Turn on an existing session is logged）
//	  Given 主對話的 brain，有可注入的記憶與一筆已完成待通知的 followup
//	  When 送訊息、心跳、記憶通知、交付 followup 結果、設定 system prompt、/reset
//	  Then 開 session 的靜默回合是 session_open、訊息是 chat、心跳是 heartbeat、記憶通知是 memory_notice、followup 結果是 followup_result、system prompt 是 session_open、關閉前摘要是 session_summary；沒有任何回合是 unknown
//
// spectra-scenario: ai-run-log / Turn on an existing session is logged
func Test_Brain_StatesTheRunKindOfEveryTurn(t *testing.T) {
	fixture, repository := followupFixture(t)
	fixture.answerSummary("摘要")
	_, _ = fixture.memories.Insert(t.Context(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	seen := 0
	// step returns the kinds of the turns act caused.
	step := func(act func()) []agent.RunKind {
		act()
		kinds := fixture.backend.snapshotKinds()
		fresh := kinds[seen:]
		seen = len(kinds)
		return fresh
	}

	opened := step(func() { _ = fixture.brain.Handle(t.Context(), message("hi")) })
	heartbeat := step(func() { fixture.brain.RunHeartbeat(t.Context(), heartbeatdomain.Turn{Prompt: "[heartbeat] 清單"}) })
	noticed := step(func() { fixture.brain.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", memory.Scope{}) })
	finishedFollowup(repository, 1001, nil, "部署完成")
	delivered := step(func() { fixture.brain.Deliver(t.Context(), "1001", nil) })
	prompted := step(func() { fixture.brain.SetSystemPrompt(t.Context(), "1001", nil, "只講重點") })
	reloaded := step(func() { fixture.brain.Reload(t.Context(), "1001", nil) })

	if len(opened) < 3 || opened[len(opened)-1] != agent.RunChat || slices.ContainsFunc(opened[:len(opened)-1], func(kind agent.RunKind) bool { return kind != agent.RunSessionOpen }) {
		t.Errorf("first message: %v, want the silent turns of a new session then chat", opened)
	}
	for _, expected := range []struct {
		name string
		got  []agent.RunKind
		want agent.RunKind
	}{
		{"heartbeat", heartbeat, agent.RunHeartbeat},
		{"memory notice", noticed, agent.RunMemoryNotice},
		{"followup result", delivered, agent.RunFollowupResult},
		{"system prompt", prompted, agent.RunSessionOpen},
	} {
		if !slices.Equal(expected.got, []agent.RunKind{expected.want}) {
			t.Errorf("%s: %v, want [%s]", expected.name, expected.got, expected.want)
		}
	}
	if len(reloaded) < 2 || reloaded[0] != agent.RunSessionSummary || slices.ContainsFunc(reloaded[1:], func(kind agent.RunKind) bool { return kind != agent.RunSessionOpen }) {
		t.Errorf("reload: %v, want the summary then the silent turns of the new session", reloaded)
	}
	if kinds := fixture.backend.snapshotKinds(); slices.Contains(kinds, agent.RunUnknown) {
		t.Errorf("turns without a kind: %v (prompts %s)", kinds, strings.Join(fixture.backend.snapshotPrompts(), " | "))
	}
}

// Feature: AI 用量日誌
//
//	Scenario: 建議討論的回合是 advice_discussion（ai-run-log: Every AI turn writes one usage log line）
//	  Given 建議 7 的討論
//	  When 使用者回覆建議通知
//	  Then 該回合的工作種類是 advice_discussion
func Test_Brain_StatesTheRunKindOfAnAdviceDiscussion(t *testing.T) {
	fixture := discussionFixture(t, discussed())
	fixture.adviceReplies()

	if err := fixture.brain.Handle(t.Context(), replyMessage("補一句")); err != nil {
		t.Fatal(err)
	}

	if kinds := fixture.backend.snapshotKinds(); !slices.Equal(kinds, []agent.RunKind{agent.RunAdviceDiscussion}) {
		t.Fatalf("kinds = %v, want [advice_discussion]", kinds)
	}
}
