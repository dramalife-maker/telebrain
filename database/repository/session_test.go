package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/session"

	"pkg/rdbms"
)

func newSessionFixture(t *testing.T) (context.Context, *SessionRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "session.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, NewSessionRepository(db)
}

// Feature: 對話 session 持久化
//
//	Scenario: 一般對話與話題各存一筆，重複寫入覆蓋（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 空的 sessions 表
//	  When 寫入 chat 1001 的一般對話與話題 "42"，再覆寫一般對話並讀回
//	  Then 每個對話各有一筆；覆寫後 session id 與 agent 更新，其他對話不受影響，沒有紀錄的對話讀回 nil
func Test_SessionRepository_UpsertThenGet(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic := "42"

	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", ACPSessionID: "acp-1", Agent: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", ThreadID: &topic, ACPSessionID: "acp-topic", Agent: "claude-code"}); err != nil {
		t.Fatal(err)
	}
	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", ACPSessionID: "acp-2", Agent: "other", SystemPrompt: stringPointer("hi")}); err != nil {
		t.Fatal(err)
	}

	main, err := repository.Get(ctx, "1001", nil)
	if err != nil || main == nil || main.ACPSessionID != "acp-2" || main.Agent != "other" || main.ThreadID != nil || main.SystemPrompt == nil || *main.SystemPrompt != "hi" {
		t.Fatalf("main = %+v err = %v", main, err)
	}
	other, err := repository.Get(ctx, "1001", &topic)
	if err != nil || other == nil || other.ACPSessionID != "acp-topic" || other.ThreadID == nil || *other.ThreadID != "42" {
		t.Fatalf("topic = %+v err = %v", other, err)
	}
	none, err := repository.Get(ctx, "9999", nil)
	if err != nil || none != nil {
		t.Fatalf("missing = %+v err = %v", none, err)
	}
}
