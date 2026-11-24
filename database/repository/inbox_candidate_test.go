package repository

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/inbox"

	"pkg/rdbms"
)

// Feature: 收件匣已處理集合
//
//	Scenario: 已處理集合只含 captured 與 dismissed 的候選，鍵為 (chat, thread key, message)（go-inbox-capture: JSONL writes do not lose records）
//	  Given inbox_candidates 有 pending、captured、dismissed 各一列，其中 dismissed 在 topic 裡
//	  When 讀已處理集合
//	  Then 只含 captured 與 dismissed 兩筆；topic 那筆的 thread key 為 "42"，另一筆為空字串
func Test_InboxCandidateRepository_ListProcessed(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, status) VALUES (?, ?, ?, 'x', ?)`
	for _, row := range []struct {
		chat      int64
		thread    string
		message   int64
		status    string
		processed bool
	}{{111, "", 1, "pending", false}, {111, "", 2, "captured", true}, {-100, "42", 3, "dismissed", true}} {
		if err := db.WithContext(ctx).Exec(insert, row.chat, row.thread, row.message, row.status).Error; err != nil {
			t.Fatal(err)
		}
	}

	got, err := NewInboxCandidateRepository(db).ListProcessed(ctx)

	want := inbox.ProcessedSet{{ChatID: 111, MessageID: 2}: {}, {ChatID: -100, ThreadKey: "42", MessageID: 3}: {}}
	if err != nil || len(got) != 2 {
		t.Fatalf("set %v, err %v", got, err)
	}
	for key := range want {
		if _, found := got[key]; !found {
			t.Fatalf("set %v lacks %v", got, key)
		}
	}
}

// Feature: 收件匣已處理集合
//
//	Scenario: 沒有任何候選時回空集合，不是錯誤（go-inbox-capture: JSONL writes do not lose records）
//	  Given 空的 inbox_candidates
//	  When 讀已處理集合
//	  Then 空集合、沒有錯誤
func Test_InboxCandidateRepository_ListProcessed_Empty(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "inbox.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}

	got, err := NewInboxCandidateRepository(db).ListProcessed(ctx)

	if err != nil || len(got) != 0 {
		t.Fatalf("set %v, err %v", got, err)
	}
}
