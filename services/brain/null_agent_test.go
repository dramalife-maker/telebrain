package brain_test

import (
	"strings"
	"testing"
	"time"

	"telebrain/domain/session"
)

// Feature: 大腦對話往返
//
//	Scenario: 紀錄的 agent 為空時用預設 agent 開新 session 並帶入摘要（go-sessions-schema: Brain falls back to the default agent when the session agent is empty）
//	  Given 主對話的紀錄 agent 為 NULL、有舊的 session id 與摘要，預設大腦 agent 是 fake
//	  When 送出訊息
//	  Then 以 fake 解析 agent、只開新 session 不恢復、介紹文字含摘要，紀錄改寫成 fake 與新的 session id
func Test_Brain_Handle_EmptyAgent_OpensNewSessionWithSummary(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("好", "plain")
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "acp-old"}, time.Now())
	_ = fixture.sessions.SetSummary(t.Context(), "1001", nil, "上次在談報價", time.Now())

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	prompts := strings.Join(fixture.backend.snapshotPrompts(), "\n")
	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if len(fixture.backend.resumed) != 0 || fixture.backend.opened != 1 {
		t.Fatalf("resumed=%v opened=%d", fixture.backend.resumed, fixture.backend.opened)
	}
	if len(fixture.resolver.names) != 1 || fixture.resolver.names[0] != "fake" || !strings.Contains(prompts, "上次在談報價") {
		t.Fatalf("names=%v prompts=%q", fixture.resolver.names, prompts)
	}
	if record == nil || record.Agent == nil || *record.Agent != "fake" || record.AgentSessionID != "acp-1" {
		t.Fatalf("record = %+v", record)
	}
}
