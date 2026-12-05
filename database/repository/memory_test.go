package repository

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"reflect"
	"slices"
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
		if _, err := repository.Insert(ctx, memory.Memory{Content: row.content, Scope: row.scope}, time.Now()); err != nil {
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
	id, err := repository.Insert(ctx, memory.Memory{Content: "舊內容", Scope: scope}, time.Now())
	if err != nil {
		t.Fatal(err)
	}

	updateErr := repository.UpdateFields(ctx, id, memory.Changes{Content: stringPointer("新內容")}, time.Now())
	stored, getErr := repository.Get(ctx, id)
	removed, deleteErr := repository.Delete(ctx, id)
	_, missingGet := repository.Get(ctx, id)
	missingUpdate := repository.UpdateFields(ctx, id, memory.Changes{Content: stringPointer("x")}, time.Now())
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

// Feature: 長期記憶儲存
//
//	Scenario: 新欄位讀寫、過期過濾含當天、只改給了的欄位、標籤清單
//	  Given 有全部欄位、昨天到期、今天到期、沒有任何新欄位的記憶
//	  When 讀回、以今天列出有效記憶、清掉標籤並改有效期、列出標籤
//	  Then 欄位原樣讀回、沒給的是空；昨天到期的不列、今天到期的列；清掉的欄位是 NULL 而其他不變；標籤去重排序
func Test_MemoryRepository_DetailsExpiryAndTags(t *testing.T) {
	ctx, repository := newMemoryFixture(t)
	scope := memory.Scope{ChatID: stringPointer("1001")}
	advice := int64(212)
	full := memory.Memory{Content: "週五部署", Scope: scope, Title: "部署時間", Tag: "ProjectX", ExpiresAt: "2026-12-12", SourceAdviceID: &advice}
	var ids []int64
	for _, stored := range []memory.Memory{
		full,
		{Content: "昨天到期", Scope: scope, Tag: "部門", ExpiresAt: "2026-12-11"},
		{Content: "沒有欄位", Scope: scope},
		{Content: "別的聊天", Scope: memory.Scope{ChatID: stringPointer("2002")}, Tag: "ProjectX"},
	} {
		id, err := repository.Insert(ctx, stored, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}

	read, readErr := repository.Get(ctx, ids[0])
	bare, bareErr := repository.Get(ctx, ids[2])
	active, activeErr := repository.ListActive(ctx, scope, "2026-12-12")
	tags, tagsErr := repository.Tags(ctx)
	clear, later := "", "2026-12-20"
	updateErr := repository.UpdateFields(ctx, ids[0], memory.Changes{Tag: &clear, ExpiresAt: &later}, time.Now())
	updated, updatedErr := repository.Get(ctx, ids[0])
	var nullTags int64
	countErr := repository.db.Raw("SELECT COUNT(*) FROM memories WHERE id = ? AND tag IS NULL", ids[0]).Scan(&nullTags).Error

	if err := errors.Join(readErr, bareErr, activeErr, tagsErr, updateErr, updatedErr, countErr); err != nil {
		t.Fatal(err)
	}
	full.ID = ids[0]
	if !reflect.DeepEqual(read, full) || bare.Title != "" || bare.Tag != "" || bare.ExpiresAt != "" || bare.SourceAdviceID != nil {
		t.Fatalf("read = %+v, bare = %+v", read, bare)
	}
	if len(active) != 2 || active[0].ID != ids[0] || active[1].ID != ids[2] {
		t.Fatalf("active = %+v", active)
	}
	if !slices.Equal(tags, []string{"ProjectX", "部門"}) {
		t.Fatalf("tags = %v", tags)
	}
	full.Tag, full.ExpiresAt = "", later
	if !reflect.DeepEqual(updated, full) || nullTags != 1 {
		t.Fatalf("updated = %+v, NULL tags %d", updated, nullTags)
	}
}
