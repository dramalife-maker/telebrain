package brain_test

import (
	"testing"
	"time"

	"telebrain/domain/session"
)

// Feature: 大腦對話往返
//
//	Scenario: session id 在第一回合之後才有時，回合結束後補寫紀錄（go-codex-headless: The codex thread id becomes the session id with the first turn）
//	  Given 後端開出的 session 一開始沒有 id，第一回合後 id 為 T1
//	  When 主對話送出訊息（介紹回合與這則訊息都跑完）
//	  Then 紀錄的 session id 是 T1
func Test_Brain_Handle_LateSessionID_IsStoredAfterTheFirstTurn(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.backend.lateID = "T1"
	fixture.queueReply("好", "plain")

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	record, _ := fixture.sessions.Get(t.Context(), "1001", nil)
	if record == nil || record.AgentSessionID != "T1" || record.Agent == nil || *record.Agent != "fake" {
		t.Fatalf("record = %+v", record)
	}
}

// Feature: 大腦對話往返
//
//	Scenario: 紀錄的 session id 為空時不嘗試恢復（go-codex-headless: The codex thread id becomes the session id with the first turn）
//	  Given 紀錄有 agent other 但 session id 為空字串
//	  When 送出訊息
//	  Then 只呼叫 Open、沒有呼叫 Resume，仍以 other 解析 agent
func Test_Brain_Handle_EmptyStoredID_OpensInsteadOfResuming(t *testing.T) {
	fixture := newFixture(t, nil)
	fixture.queueReply("好", "plain")
	_ = fixture.sessions.Upsert(t.Context(), session.Record{ChatID: "1001", AgentSessionID: "", Agent: stringPointer("other")}, time.Now())

	_ = fixture.brain.Handle(t.Context(), message("ping"))

	if len(fixture.backend.resumed) != 0 || fixture.backend.opened != 1 {
		t.Fatalf("resumed=%v opened=%d", fixture.backend.resumed, fixture.backend.opened)
	}
	if len(fixture.resolver.names) != 1 || fixture.resolver.names[0] != "other" {
		t.Fatalf("names = %v", fixture.resolver.names)
	}
}
