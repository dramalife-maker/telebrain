package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/domain/memory"

	"pkg/rdbms"
)

func newMemoryFixture(t *testing.T) (context.Context, *MemoryRepository) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	return ctx, NewMemoryRepository(db)
}

// Feature: 長期記憶儲存
//
//	Scenario: 寫入、讀回、計數與依範圍列出（go-commands-memory: Long-term memory parity）
//	  Given 一筆全域、一筆聊天室主聊天、話題 11 與話題 12 各一筆記憶
//	  When 依各範圍列出可見記憶與計數
//	  Then 全域看得到全域；主聊天看到全域與主聊天；話題 11 看到全域與話題 11；沒有聊天室的範圍只看到全域；計數只算完全相同的範圍；全部列出依 id 排序
func Test_MemoryRepository_ScopesListingAndCounting(t *testing.T) {
	ctx, repository := newMemoryFixture(t)
	chat, topic11, topic12 := stringPointer("1001"), stringPointer("11"), stringPointer("12")
	for _, row := range []struct {
		content string
		scope   memory.Scope
	}{
		{"全域", memory.Scope{}}, {"主聊天", memory.Scope{ChatID: chat}},
		{"話題 11", memory.Scope{ChatID: chat, ThreadID: topic11}}, {"話題 12", memory.Scope{ChatID: chat, ThreadID: topic12}},
	} {
		if _, err := repository.Insert(ctx, row.content, row.scope, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	contents := func(scope memory.Scope) []string {
		memories, err := repository.ListVisible(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		var result []string
		for _, stored := range memories {
			result = append(result, stored.Content)
		}
		return result
	}

	tests := []struct {
		name  string
		scope memory.Scope
		want  string
	}{
		{name: "global only", scope: memory.Scope{}, want: "全域"},
		{name: "main chat", scope: memory.Scope{ChatID: chat}, want: "全域,主聊天"},
		{name: "topic 11", scope: memory.Scope{ChatID: chat, ThreadID: topic11}, want: "全域,話題 11"},
		{name: "another chat", scope: memory.Scope{ChatID: stringPointer("2002")}, want: "全域"},
	}
	for _, testCase := range tests {
		got := ""
		for index, content := range contents(testCase.scope) {
			if index > 0 {
				got += ","
			}
			got += content
		}
		if got != testCase.want {
			t.Fatalf("%s: visible = %q, want %q", testCase.name, got, testCase.want)
		}
	}
	globalCount, _ := repository.Count(ctx, memory.Scope{})
	mainCount, _ := repository.Count(ctx, memory.Scope{ChatID: chat})
	if globalCount != 1 || mainCount != 1 {
		t.Fatalf("counts = %d, %d", globalCount, mainCount)
	}
	all, err := repository.ListAll(ctx)
	if err != nil || len(all) != 4 || all[0].Content != "全域" || all[3].Content != "話題 12" || all[0].ID >= all[1].ID {
		t.Fatalf("all = %+v err = %v", all, err)
	}
}

// Feature: 長期記憶儲存
//
//	Scenario: 更新內容不動範圍、刪除、找不到（go-commands-memory: Long-term memory parity）
//	  Given 話題 11 的一筆記憶
//	  When 更新內容、讀回、刪除，再讀、更新、刪除不存在的 id
//	  Then 更新只改內容；刪除回 true；之後讀與更新回 ErrNotFound、再刪回 false
func Test_MemoryRepository_UpdateGetDelete(t *testing.T) {
	ctx, repository := newMemoryFixture(t)
	scope := memory.Scope{ChatID: stringPointer("1001"), ThreadID: stringPointer("11")}
	id, err := repository.Insert(ctx, "舊內容", scope, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	updateErr := repository.UpdateContent(ctx, id, "新內容", time.Now())
	stored, getErr := repository.Get(ctx, id)
	removed, deleteErr := repository.Delete(ctx, id)
	_, missingGet := repository.Get(ctx, id)
	missingUpdate := repository.UpdateContent(ctx, id, "x", time.Now())
	removedAgain, _ := repository.Delete(ctx, id)

	if updateErr != nil || getErr != nil || stored.Content != "新內容" || !stored.Scope.Equal(scope) {
		t.Fatalf("update: %v, get: %v, stored: %+v", updateErr, getErr, stored)
	}
	if !removed || deleteErr != nil || removedAgain {
		t.Fatalf("delete: %v %v, again %v", removed, deleteErr, removedAgain)
	}
	if !errors.Is(missingGet, memory.ErrNotFound) || !errors.Is(missingUpdate, memory.ErrNotFound) {
		t.Fatalf("missing: %v, %v", missingGet, missingUpdate)
	}
}
