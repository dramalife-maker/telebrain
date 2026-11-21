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
	if err := db.WithContext(ctx).Exec("INSERT INTO agents (name, profile) VALUES ('claude-code', 'claude-code'), ('other', 'cursor')").Error; err != nil {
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

	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: stringPointer("claude-code")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-topic", Agent: stringPointer("claude-code")}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: "acp-2", Agent: stringPointer("other"), SystemPrompt: stringPointer("hi")}, time.Now()); err != nil {
		t.Fatal(err)
	}

	main, err := repository.Get(ctx, "1001", nil)
	if err != nil || main == nil || main.AgentSessionID != "acp-2" || main.Agent == nil || *main.Agent != "other" || main.ThreadID != nil || main.SystemPrompt == nil || *main.SystemPrompt != "hi" {
		t.Fatalf("main = %+v err = %v", main, err)
	}
	other, err := repository.Get(ctx, "1001", &topic)
	if err != nil || other == nil || other.AgentSessionID != "acp-topic" || other.ThreadID == nil || *other.ThreadID != "42" {
		t.Fatalf("topic = %+v err = %v", other, err)
	}
	none, err := repository.Get(ctx, "9999", nil)
	if err != nil || none != nil {
		t.Fatalf("missing = %+v err = %v", none, err)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: 摘要寫入、覆寫與清除不影響 session 紀錄，列表帶專案名稱（go-commands-memory: Reset summary parity）
//	  Given 一筆主聊天 session 與一筆話題 session
//	  When 寫入主聊天摘要、再覆寫 session id、清除摘要、列出
//	  Then 摘要讀得回來且覆寫 session id 時保留；空文字清除；列表含兩筆與其摘要欄位，只動指定的對話
func Test_SessionRepository_SummaryAndList(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	topic := "42"
	_ = repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: "acp-1", Agent: stringPointer("claude-code")}, time.Now())
	_ = repository.Upsert(ctx, session.Record{ChatID: "1001", ThreadID: &topic, AgentSessionID: "acp-t", Agent: stringPointer("claude-code")}, time.Now())

	if err := repository.SetSummary(ctx, "1001", nil, "上次在談報價", time.Now()); err != nil {
		t.Fatal(err)
	}
	_ = repository.Upsert(ctx, session.Record{ChatID: "1001", AgentSessionID: "acp-2", Agent: stringPointer("claude-code")}, time.Now())
	main, _ := repository.Get(ctx, "1001", nil)
	other, _ := repository.Get(ctx, "1001", &topic)
	listed, listErr := repository.List(ctx)

	if main.Summary == nil || *main.Summary != "上次在談報價" || main.AgentSessionID != "acp-2" || other.Summary != nil {
		t.Fatalf("main = %+v, topic = %+v", main, other)
	}
	if listErr != nil || len(listed) != 2 {
		t.Fatalf("listed = %+v, err = %v", listed, listErr)
	}
	if err := repository.SetSummary(ctx, "1001", nil, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if cleared, _ := repository.Get(ctx, "1001", nil); cleared.Summary != nil {
		t.Fatalf("summary not cleared: %+v", cleared)
	}
}

// Feature: 對話 session 持久化
//
//	Scenario: 更新時間以台灣時間加 +08:00 寫入，列表以時間新到舊排序（go-time-model: Taiwan time only）
//	  Given 兩筆 session，更新時間不同
//	  When 寫入後讀取原始文字並列出
//	  Then 文字帶 +08:00；較晚更新的排在前面，UpdatedAt 為寫入的時刻
func Test_SessionRepository_StoresUpdateTimeWithOffset(t *testing.T) {
	ctx, repository := newSessionFixture(t)
	older := time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC)
	newer := older.Add(time.Hour)
	_ = repository.Upsert(ctx, session.Record{ChatID: "10", AgentSessionID: "a", Agent: stringPointer("claude-code")}, older)
	_ = repository.Upsert(ctx, session.Record{ChatID: "20", AgentSessionID: "b", Agent: stringPointer("claude-code")}, newer)

	var stored string
	rawErr := repository.db.WithContext(ctx).Raw("SELECT updated_at FROM sessions WHERE chat_id = 20").Scan(&stored).Error
	listed, listErr := repository.List(ctx)

	if rawErr != nil || stored != "2026-11-20 11:00:00+08:00" {
		t.Fatalf("stored = %q, err = %v", stored, rawErr)
	}
	if listErr != nil || len(listed) != 2 || listed[0].ChatID != "20" || !listed[0].UpdatedAt.Equal(newer) {
		t.Fatalf("listed = %+v err = %v", listed, listErr)
	}
}
