package command_test

import (
	"context"
	"testing"

	"telebrain/application/session/command"
	"telebrain/application/session/query"
	"telebrain/application/session/unit_test/fake"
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
		{name: "complete", record: session.Record{ChatID: "1001", ACPSessionID: "acp-1", Agent: "claude-code"}},
		{name: "blank session id", record: session.Record{ChatID: "1001", ACPSessionID: " ", Agent: "claude-code"}, wantErr: true},
		{name: "blank agent", record: session.Record{ChatID: "1001", ACPSessionID: "acp-1"}, wantErr: true},
		{name: "blank chat", record: session.Record{ACPSessionID: "acp-1", Agent: "claude-code"}, wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository := fake.NewSessions()

			err := command.NewUpsertSession(repository).Handle(context.Background(), testCase.record)
			stored, getErr := query.NewGetSession(repository).Handle(context.Background(), testCase.record.ChatID, nil)

			if (err != nil) != testCase.wantErr || getErr != nil || (stored != nil) == testCase.wantErr {
				t.Fatalf("err=%v getErr=%v stored=%+v", err, getErr, stored)
			}
		})
	}
}
