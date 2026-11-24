package brain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/domain/memory"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

// withCursor adds an enabled agent named cursor and a disabled one named off next to fake.
func withCursor(options *brainOptions) {
	options.Agents = map[string]settingsdomain.AgentConfig{
		"fake":   {Enabled: true, GoodAt: "測試"},
		"cursor": {Enabled: true},
		"off":    {Enabled: false},
	}
}

const switchedReply = "已切換到 agent cursor 並重建 session。"

// Feature: /agent 切換
//
//	Scenario: 話題先摘要、關閉、再開新 session 並只注入摘要（go-agent-switch-notify: Agent switch parity）
//	  Given 話題 11 的 session，agent 以「上次在談報價」回應摘要請求，另有一筆全域記憶
//	  When 呼叫 SwitchAgent 切到 cursor
//	  Then 舊 session 最後收到摘要請求並被關閉、摘要存入；新 session 只收到延續摘要（沒有開場說明與記憶）；用 cursor 解析 agent；紀錄的 agent 是 cursor；回「已切換到 agent cursor 並重建 session。」
func Test_Brain_SwitchAgent_TopicSummarizesThenInjectsSummaryOnly(t *testing.T) {
	fixture := newFixture(t, withCursor)
	fixture.answerSummary("上次在談報價")
	_, _ = fixture.memories.Insert(t.Context(), "全域規則", memory.Scope{}, time.Now())
	topic := "11"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", &topic, "cursor")

	old, fresh := promptsOf(fixture, 0), promptsOf(fixture, 1)
	if reply != switchedReply {
		t.Fatalf("reply = %q", reply)
	}
	if !strings.HasPrefix(old[len(old)-1], summaryRequestMarker) || !fixture.backend.sessions[0].closed {
		t.Fatalf("old session: prompts %q closed %v", old, fixture.backend.sessions[0].closed)
	}
	if len(fresh) != 1 || fresh[0] != summaryInjection+"上次在談報價" {
		t.Fatalf("new session prompts = %q", fresh)
	}
	if last := fixture.resolver.names[len(fixture.resolver.names)-1]; last != "cursor" {
		t.Fatalf("resolved agents = %v", fixture.resolver.names)
	}
	record, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	if record == nil || record.Agent == nil || *record.Agent != "cursor" || fixture.storedSummary(t, &topic) != "上次在談報價" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: /agent 切換
//
//	Scenario: 主聊天的新 session 依序收到開場說明、記憶、摘要（go-agent-switch-notify: Agent switch parity）
//	  Given 主聊天 session、agent 以「上次在談報價」回應摘要請求、一筆全域記憶
//	  When 切換到 cursor
//	  Then 新 session 依序收到開場說明、記憶清單、延續摘要；摘要請求在舊 session 被關閉之前
func Test_Brain_SwitchAgent_MainChatInjectsInOrder(t *testing.T) {
	fixture := newFixture(t, withCursor)
	fixture.answerSummary("上次在談報價")
	_, _ = fixture.memories.Insert(t.Context(), "全域規則", memory.Scope{}, time.Now())
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", nil, "cursor")

	fresh := promptsOf(fixture, 1)
	if reply != switchedReply || len(fresh) != 3 || !strings.Contains(fresh[0], "你是 telebrain 的協調者") ||
		fresh[1] != memoryListPrefix+"#1: [全域] 全域規則" || fresh[2] != summaryInjection+"上次在談報價" {
		t.Fatalf("reply %q, new session prompts = %q", reply, fresh)
	}
	if !fixture.backend.sessions[0].closed {
		t.Fatal("the old session was not closed")
	}
}

// Feature: /agent 切換
//
//	Scenario: 摘要失敗仍切換且保留舊摘要（go-agent-switch-notify: Agent switch parity）
//	  Given 已存舊摘要「舊摘要」的主聊天 session，摘要請求失敗
//	  When 切換到 cursor
//	  Then 仍切換成功，儲存的摘要還是「舊摘要」，新 session 收到舊摘要
func Test_Brain_SwitchAgent_FailedSummaryStillSwitches(t *testing.T) {
	fixture := newFixture(t, withCursor)
	fixture.backend.script = func(_ context.Context, _ *fakeSession, prompt string) error {
		if strings.HasPrefix(prompt, summaryRequestMarker) {
			return errors.New("summary failed")
		}
		return nil
	}
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	_ = fixture.sessions.SetSummary(t.Context(), "1001", nil, "舊摘要", time.Now())

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", nil, "cursor")

	fresh := strings.Join(promptsOf(fixture, 1), "\n")
	if reply != switchedReply || fixture.storedSummary(t, nil) != "舊摘要" || !strings.Contains(fresh, summaryInjection+"舊摘要") {
		t.Fatalf("reply %q, stored %q, new session prompts %q", reply, fixture.storedSummary(t, nil), fresh)
	}
}

// Feature: /agent 切換
//
//	Scenario: 不存在或停用的 agent 不改 session（go-agent-switch-notify: Agent switch parity）
//	  Given 活著的主聊天 session
//	  When 切換到不存在的 nope 與已停用的 off
//	  Then 回「找不到 agent "名稱"。」，不送摘要請求、舊 session 沒被關閉、沒有開新 session、紀錄的 agent 不變
func Test_Brain_SwitchAgent_UnknownOrDisabled_ChangesNothing(t *testing.T) {
	fixture := newFixture(t, withCursor)
	_ = fixture.brain.Handle(t.Context(), message("ping"))
	promptsBefore := len(promptsOf(fixture, 0))

	unknown := fixture.brain.SwitchAgent(t.Context(), "1001", nil, "nope")
	disabled := fixture.brain.SwitchAgent(t.Context(), "1001", nil, "off")

	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if unknown != `找不到 agent "nope"。` || disabled != `找不到 agent "off"。` {
		t.Fatalf("replies = %q, %q", unknown, disabled)
	}
	if len(fixture.backend.sessions) != 1 || fixture.backend.sessions[0].closed || len(promptsOf(fixture, 0)) != promptsBefore {
		t.Fatalf("sessions %d, closed %v, prompts %q", len(fixture.backend.sessions), fixture.backend.sessions[0].closed, promptsOf(fixture, 0))
	}
	if record == nil || record.Agent == nil || *record.Agent != "fake" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: /agent 切換
//
//	Scenario: 專案綁定與 system prompt 在切換後保留（go-agent-switch-notify: Agent switch parity）
//	  Given 紀錄綁定專案 5 並有 system prompt 的主聊天 session
//	  When 切換到 cursor
//	  Then 紀錄仍是專案 5 與同一個 system prompt，新 session 先收到 system prompt
func Test_Brain_SwitchAgent_KeepsProjectBindingAndSystemPrompt(t *testing.T) {
	fixture := newFixture(t, withCursor)
	project, systemPrompt := int64(5), "專案規則"
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "acp-old", Agent: text("fake"), ProjectID: &project, SystemPrompt: &systemPrompt}, time.Now())
	_ = fixture.brain.Handle(t.Context(), message("ping"))

	reply := fixture.brain.SwitchAgent(t.Context(), "1001", nil, "cursor")

	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	var fresh []string
	for index := range fixture.backend.sessions {
		if len(promptsOf(fixture, index)) > 0 && promptsOf(fixture, index)[0] == systemPrompt && index > 0 {
			fresh = promptsOf(fixture, index)
		}
	}
	if reply != switchedReply || record == nil || record.ProjectID == nil || *record.ProjectID != 5 || record.SystemPrompt == nil || *record.SystemPrompt != systemPrompt || len(fresh) == 0 {
		t.Fatalf("reply %q, record %+v, new session prompts %q", reply, record, fresh)
	}
}
