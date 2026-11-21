package brain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/session"
)

// disabledAgentResolver refuses the names in disabled the way the real resolver does and resolves the others.
type disabledAgentResolver struct {
	backend  *fakeBackend
	disabled map[string]bool
}

func (resolver *disabledAgentResolver) Resolve(_ context.Context, name string) (agent.Resolved, error) {
	if resolver.disabled[name] {
		return agent.Resolved{}, errors.New(`agent "` + name + `" 已停用`)
	}
	return agent.Resolved{Backend: resolver.backend}, nil
}

// Feature: 紀錄的 agent 已停用
//
//	Scenario: 紀錄的 agent 存在但已停用時回傳錯誤，不開 session、不改紀錄（go-gate-parity-fixes: Removed agents fall back on resume）
//	  Given 主對話的紀錄綁 agent off（已停用），有舊的 session id 與摘要
//	  When 送出訊息
//	  Then Handle 回傳「agent "off" 已停用」；沒有 resume、沒有開 session、沒有任何 prompt；紀錄的 agent、session id 與摘要不變
func Test_Brain_Handle_DisabledAgent_ReturnsErrorWithoutOpeningSession(t *testing.T) {
	resolver := &disabledAgentResolver{disabled: map[string]bool{"off": true}}
	fixture := newFixture(t, func(options *brainOptions) { options.Resolver = resolver })
	resolver.backend = fixture.backend
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "acp-old", Agent: text("off")}, time.Now())
	_ = fixture.sessions.SetSummary(t.Context(), "1001", nil, "上次在談報價", time.Now())

	err := fixture.brain.Handle(t.Context(), message("ping"))

	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if err == nil || err.Error() != `agent "off" 已停用` {
		t.Fatalf("err = %v", err)
	}
	if len(fixture.backend.resumed) != 0 || len(fixture.backend.sessions) != 0 || len(fixture.backend.snapshotPrompts()) != 0 {
		t.Fatalf("resumed %v, sessions %d, prompts %q", fixture.backend.resumed, len(fixture.backend.sessions), fixture.backend.snapshotPrompts())
	}
	if record == nil || record.Agent == nil || *record.Agent != "off" || record.AgentSessionID != "acp-old" || record.Summary == nil || *record.Summary != "上次在談報價" {
		t.Fatalf("record = %+v", record)
	}
}
