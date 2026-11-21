package command_test

import (
	"context"
	"testing"
	"time"

	"telebrain/application/session/command"
	"telebrain/application/session/query"
	"telebrain/application/session/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/session"
)

// Feature: 對話 session 記錄
//
//	Scenario: 寫入後可讀回，缺欄位被拒（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 空的記錄庫
//	  When 寫入完整記錄、缺 session id、缺 agent、缺 chat id 的記錄
//	  Then 完整記錄可由 GetSession 讀回，其餘回傳錯誤且不寫入
func Test_UpsertSession_Handle_ValidatesAndStores_Table(t *testing.T) {
	tests := []struct {
		name    string
		record  session.Record
		wantErr bool
	}{
		{name: "complete", record: session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: agentPointer("claude-code")}},
		{name: "blank session id", record: session.Record{ChatID: "1001", AgentSessionID: " ", Agent: agentPointer("claude-code")}, wantErr: true},
		{name: "blank agent", record: session.Record{ChatID: "1001", AgentSessionID: "acp-1"}, wantErr: true},
		{name: "blank agent text", record: session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: agentPointer(" ")}, wantErr: true},
		{name: "blank chat", record: session.Record{AgentSessionID: "acp-1", Agent: agentPointer("claude-code")}, wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository, publisher := fake.NewSessions(), &todofake.Publisher{}

			err := command.NewUpsertSession(repository, publisher, time.Now).Handle(context.Background(), testCase.record)
			stored, getErr := query.NewGetSession(repository).Handle(context.Background(), testCase.record.ChatID, nil)

			if (err != nil) != testCase.wantErr || getErr != nil || (stored != nil) == testCase.wantErr {
				t.Fatalf("err=%v getErr=%v stored=%+v", err, getErr, stored)
			}
			if wantPublished := !testCase.wantErr; (len(publisher.Topics()) == 1) != wantPublished {
				t.Fatalf("published %v, want a sessions event only on success", publisher.Topics())
			}
		})
	}
}

// Feature: 對話 session 摘要
//
//	Scenario: 寫入與清除摘要並發布 sessions，列出 session（go-commands-memory: Reset summary parity）
//	  Given 一筆主聊天 session
//	  When 寫入摘要、再以空文字清除、列出
//	  Then 每次寫入都發布 sessions；摘要在紀錄中被寫入與清除；列表含該 session
func Test_SetSessionSummary_Handle_PublishesAndStores(t *testing.T) {
	repository, publisher := fake.NewSessions(), &todofake.Publisher{}
	_ = command.NewUpsertSession(repository, publisher, time.Now).Handle(context.Background(), session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: agentPointer("claude-code")})
	handler := command.NewSetSessionSummary(repository, publisher, time.Now)

	setErr := handler.Handle(context.Background(), "1001", nil, "摘要")
	stored, _ := query.NewGetSession(repository).Handle(context.Background(), "1001", nil)
	clearErr := handler.Handle(context.Background(), "1001", nil, "")
	cleared, _ := query.NewGetSession(repository).Handle(context.Background(), "1001", nil)
	listed, listErr := query.NewListSessions(repository).Handle(context.Background())

	if setErr != nil || clearErr != nil || stored.Summary == nil || *stored.Summary != "摘要" || cleared.Summary != nil {
		t.Fatalf("set=%v clear=%v stored=%+v cleared=%+v", setErr, clearErr, stored, cleared)
	}
	if len(publisher.Topics()) != 3 || listErr != nil || len(listed) != 1 || listed[0].AgentSessionID != "acp-1" {
		t.Fatalf("published %v, listed %+v (%v)", publisher.Topics(), listed, listErr)
	}
}

func agentPointer(name string) *string { return &name }
