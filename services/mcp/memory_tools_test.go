package mcp

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/event"
	"telebrain/domain/memory"
)

func newMemoryTools() (*MemoryTools, *fake.Memories, *todofake.Publisher) {
	repository, publisher := fake.NewMemories(), &todofake.Publisher{}
	return NewMemoryTools(
		command.NewAddMemory(repository, publisher, time.Now), command.NewUpdateMemory(repository, publisher, time.Now),
		command.NewRemoveMemory(repository, publisher), query.NewListVisibleMemories(repository), query.NewListActiveMemories(repository, time.Now), &recordingNotifier{}, time.Now,
	), repository, publisher
}

func newMemoryToolsWithNotifier() (*MemoryTools, *recordingNotifier) {
	repository, publisher, notifier := fake.NewMemories(), &todofake.Publisher{}, &recordingNotifier{}
	return NewMemoryTools(
		command.NewAddMemory(repository, publisher, time.Now), command.NewUpdateMemory(repository, publisher, time.Now),
		command.NewRemoveMemory(repository, publisher), query.NewListVisibleMemories(repository), query.NewListActiveMemories(repository, time.Now), notifier, time.Now,
	), notifier
}

func memoryScope(chatID, threadID string) memory.Scope {
	scope := memory.Scope{ChatID: pointerTo(chatID)}
	if threadID != "" {
		scope.ThreadID = pointerTo(threadID)
	}
	return scope
}

// Feature: MCP 記憶工具
//
//	Scenario: 新增與列出綁呼叫者的 chat／thread（go-commands-memory: Long-term memory parity）
//	  Given 一筆全域記憶與話題 12 的記憶
//	  When 以聊天室 1001 話題 11 的身分 memory_add，再 memory_list；另以沒有話題的身分 memory_add
//	  Then 新增回「已新增長期記憶 #id。」並綁 (1001, 11) 且發布 memory；列表含全域（標示）與自己的、不含話題 12 與主聊天的；沒有可見記憶時回固定文字
//
// spectra-scenario: explicit-long-term-memory / memory_list returns global and own-scope entries
func Test_MemoryTools_AddAndList(t *testing.T) {
	tools, repository, publisher := newMemoryTools()
	globalID, _ := repository.Insert(context.Background(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	_, _ = repository.Insert(context.Background(), memory.Memory{Content: "話題 12 的事", Scope: memoryScope("1001", "12")}, time.Now())

	added := tools.Add(context.Background(), MemoryAddArguments{Content: " 回覆要短 ", ChatID: "1001", ThreadID: "11"})
	mainAdded := tools.Add(context.Background(), MemoryAddArguments{Content: "主聊天的事", ChatID: "1001"})
	listed := tools.List(context.Background(), MemoryListArguments{ChatID: "1001", ThreadID: "11"})
	empty := tools.List(context.Background(), MemoryListArguments{ChatID: "9999"})

	if added != "已新增長期記憶 M-3。" || mainAdded != "已新增長期記憶 M-4。" {
		t.Fatalf("added = %q, %q", added, mainAdded)
	}
	stored, _ := repository.Get(context.Background(), 3)
	if !stored.Scope.Equal(memoryScope("1001", "11")) {
		t.Fatalf("stored scope = %+v", stored.Scope)
	}
	wantList := fmt.Sprintf("M-%d [全域] 全域規則\nM-3 回覆要短", globalID)
	if listed != wantList {
		t.Fatalf("listed = %q, want %q", listed, wantList)
	}
	if strings.Contains(empty, "全域規則") == false {
		t.Fatalf("a chat without memories still sees the global one, got %q", empty)
	}
	if topics := publisher.Topics(); len(topics) != 2 || topics[0] != event.TopicMemory {
		t.Fatalf("published %v", topics)
	}
	if got := newMemoryToolsOnly().List(context.Background(), MemoryListArguments{ChatID: "1"}); got != "目前沒有長期記憶。" {
		t.Fatalf("empty list = %q", got)
	}
}

// Feature: MCP 記憶工具
//
//	Scenario: 更新與刪除只動自己的範圍，其餘一律回找不到（go-commands-memory: Long-term memory parity）
//	  Given 全域、自己（1001, 11）與別人（1001, 12）各一筆記憶
//	  When 以 (1001, 11) 的身分對三筆與不存在的 id 各 memory_update 與 memory_remove
//	  Then 自己的可更新與刪除；全域、別人的與不存在的 id 都回「錯誤：找不到長期記憶 #id。」且內容與列都不變
//
// spectra-scenario: explicit-long-term-memory / memory_update replaces own-scope content
// spectra-scenario: explicit-long-term-memory / memory_update cannot update a global entry
// spectra-scenario: explicit-long-term-memory / memory_update cannot update another thread's entry
// spectra-scenario: explicit-long-term-memory / memory_remove deletes only the caller's own-scope entry
// spectra-scenario: explicit-long-term-memory / memory_remove cannot delete a global entry
// spectra-scenario: explicit-long-term-memory / memory_remove cannot delete another thread's entry
func Test_MemoryTools_UpdateAndRemove_OwnScopeOnly(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	globalID, _ := repository.Insert(context.Background(), memory.Memory{Content: "全域規則", Scope: memory.Scope{}}, time.Now())
	ownID, _ := repository.Insert(context.Background(), memory.Memory{Content: "自己的", Scope: memoryScope("1001", "11")}, time.Now())
	otherID, _ := repository.Insert(context.Background(), memory.Memory{Content: "別人的", Scope: memoryScope("1001", "12")}, time.Now())

	for _, id := range []int64{globalID, otherID, 9999} {
		wantError := fmt.Sprintf("錯誤：找不到長期記憶 M-%d。", id)
		if got := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: id, Content: pointerTo("被改了"), ChatID: "1001", ThreadID: "11"}); got != wantError {
			t.Fatalf("update M-%d = %q", id, got)
		}
		if got := tools.Remove(context.Background(), MemoryRemoveArguments{MemoryID: id, ChatID: "1001", ThreadID: "11"}); got != wantError {
			t.Fatalf("remove M-%d = %q", id, got)
		}
	}
	updated := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: pointerTo(" 改過 "), ChatID: "1001", ThreadID: "11"})
	stored, _ := repository.Get(context.Background(), ownID)
	removed := tools.Remove(context.Background(), MemoryRemoveArguments{MemoryID: ownID, ChatID: "1001", ThreadID: "11"})

	if updated != fmt.Sprintf("已更新長期記憶 M-%d：改過", ownID) || stored.Content != "改過" || !stored.Scope.Equal(memoryScope("1001", "11")) {
		t.Fatalf("update = %q, stored = %+v", updated, stored)
	}
	if removed != fmt.Sprintf("已刪除長期記憶 M-%d。", ownID) {
		t.Fatalf("remove = %q", removed)
	}
	for _, id := range []int64{globalID, otherID} {
		if stored, err := repository.Get(context.Background(), id); err != nil || strings.Contains(stored.Content, "被改了") {
			t.Fatalf("memory M-%d changed: %+v %v", id, stored, err)
		}
	}
}

// Feature: MCP 記憶工具
//
//	Scenario: 寫入的錯誤文字（go-commands-memory: Long-term memory parity）
//	  Given 全域範圍已滿 100 筆的記憶庫
//	  When 以空 chat_id、空白內容、過長內容新增，更新成空白與過長，並在已滿的聊天室範圍新增
//	  Then 各回 Rust 版的固定錯誤文字；其他範圍不受已滿的範圍影響
func Test_MemoryTools_WriteErrors_Table(t *testing.T) {
	tooLong := strings.Repeat("字", memory.MaxChars+1)
	tools, repository, _ := newMemoryTools()
	for range memory.MaxCount {
		_, _ = repository.Insert(context.Background(), memory.Memory{Content: "已滿", Scope: memoryScope("1001", "11")}, time.Now())
	}
	ownID, _ := repository.Insert(context.Background(), memory.Memory{Content: "自己的", Scope: memoryScope("1001", "12")}, time.Now())

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "empty chat id", got: tools.Add(context.Background(), MemoryAddArguments{Content: "x"}), want: "錯誤：chat_id 不能是空的。"},
		{name: "blank content", got: tools.Add(context.Background(), MemoryAddArguments{Content: " ", ChatID: "1001", ThreadID: "12"}), want: "錯誤：記憶內容不能是空的。"},
		{name: "content too long", got: tools.Add(context.Background(), MemoryAddArguments{Content: tooLong, ChatID: "1001", ThreadID: "12"}), want: "錯誤：單筆記憶最多 1200 字。"},
		{name: "scope full", got: tools.Add(context.Background(), MemoryAddArguments{Content: "第 101 筆", ChatID: "1001", ThreadID: "11"}), want: "錯誤：長期記憶已達上限 100 筆，請先 memory_remove。"},
		{name: "update to blank", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: pointerTo(" "), ChatID: "1001", ThreadID: "12"}), want: "錯誤：記憶內容不能是空的。"},
		{name: "update too long", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: pointerTo(tooLong), ChatID: "1001", ThreadID: "12"}), want: "錯誤：單筆記憶最多 1200 字。"},
		{name: "update without chat", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: pointerTo("x")}), want: "錯誤：chat_id 不能是空的。"},
		{name: "remove without chat", got: tools.Remove(context.Background(), MemoryRemoveArguments{MemoryID: ownID}), want: "錯誤：chat_id 不能是空的。"},
		{name: "list without chat", got: tools.List(context.Background(), MemoryListArguments{}), want: "錯誤：chat_id 不能是空的。"},
	}
	for _, testCase := range tests {
		if testCase.got != testCase.want {
			t.Fatalf("%s: got %q, want %q", testCase.name, testCase.got, testCase.want)
		}
	}
	if got := tools.Add(context.Background(), MemoryAddArguments{Content: "別的範圍", ChatID: "1001", ThreadID: "12"}); !strings.HasPrefix(got, "已新增長期記憶") {
		t.Fatalf("another scope was blocked: %q", got)
	}
}

// seed stores the memories in order; their ids start at 1.
func seed(t *testing.T, repository *fake.Memories, memories ...memory.Memory) {
	t.Helper()
	for _, stored := range memories {
		if _, err := repository.Insert(context.Background(), stored, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}

const pastDay, futureDay = "2000-01-01", "2999-01-01"

// Feature: MCP 記憶按需讀取
//
//	Scenario: memory_get 回全文與相關標題；看不到的 id 回找不到；一次最多 10 筆
//	  Given 自己的 M-1、M-2（同標籤）、M-3（同標籤但過期）與別的話題的 M-4（同標籤）
//	  When 讀 M-1、M-4、不存在的 M-9，再讀空清單與 11 個 id
//	  Then M-1 有全文、有效期與相關 M-2（不含過期與看不到的）；M-4、M-9 回找不到；空清單與超量各回錯誤
//
// spectra-scenario: explicit-long-term-memory / memory_get returns full content with related titles
// spectra-scenario: explicit-long-term-memory / memory_get hides another thread's memory
func Test_MemoryTools_Get(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	own := memoryScope("1001", "")
	seed(t, repository,
		memory.Memory{Scope: own, Tag: "ProjectX", Title: "ProjectX v2.3 部署時間", Content: "週五 18:00 部署\n部署前凍結 main", ExpiresAt: futureDay},
		memory.Memory{Scope: own, Tag: "ProjectX", Title: "ProjectX 測試環境網址", Content: "https://test.invalid"},
		memory.Memory{Scope: own, Tag: "ProjectX", Title: "ProjectX v2.2 部署時間", Content: "舊的", ExpiresAt: pastDay},
		memory.Memory{Scope: memoryScope("1001", "12"), Tag: "ProjectX", Title: "ProjectX 別的話題", Content: "秘密"},
	)

	got := tools.Get(context.Background(), MemoryGetArguments{IDs: []int64{1, 4, 9}, ChatID: "1001"})
	none := tools.Get(context.Background(), MemoryGetArguments{ChatID: "1001"})
	tooMany := tools.Get(context.Background(), MemoryGetArguments{IDs: make([]int64, 11), ChatID: "1001"})
	noChat := tools.Get(context.Background(), MemoryGetArguments{IDs: []int64{1}})

	want := "M-1 [ProjectX] ProjectX v2.3 部署時間\n有效期：" + futureDay + "\n週五 18:00 部署\n部署前凍結 main\n相關：M-2 ProjectX 測試環境網址" +
		"\n\n錯誤：找不到長期記憶 M-4。\n\n錯誤：找不到長期記憶 M-9。"
	if got != want {
		t.Fatalf("memory_get = %q, want %q", got, want)
	}
	if none != "錯誤：ids 不能是空的。" || tooMany != "錯誤：一次最多讀 10 筆。" || noChat != "錯誤：chat_id 不能是空的。" {
		t.Fatalf("errors = %q, %q, %q", none, tooMany, noChat)
	}
}

// Feature: MCP 記憶按需讀取
//
//	Scenario: 過期記憶只能用編號讀到
//	  Given 一筆過期、沒有相似者的記憶
//	  When memory_list、以標題關鍵字 memory_search、memory_get
//	  Then 前兩者不列；memory_get 讀得到並標示已過期
//
// spectra-scenario: explicit-long-term-memory / Expired memory is readable by id only
func Test_MemoryTools_ExpiredIsReadableByIDOnly(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	seed(t, repository, memory.Memory{Scope: memoryScope("1001", ""), Title: "舊的部署時間", Content: "週一部署", ExpiresAt: pastDay})

	listed := tools.List(context.Background(), MemoryListArguments{ChatID: "1001"})
	searched := tools.Search(context.Background(), MemorySearchArguments{Keyword: "部署", ChatID: "1001"})
	got := tools.Get(context.Background(), MemoryGetArguments{IDs: []int64{1}, ChatID: "1001"})

	if listed != "目前沒有長期記憶。" || searched != "沒有符合的記憶" {
		t.Fatalf("list = %q, search = %q", listed, searched)
	}
	if want := "M-1 舊的部署時間\n有效期：" + pastDay + "（已過期）\n週一部署"; got != want {
		t.Fatalf("memory_get = %q, want %q", got, want)
	}
}

// Feature: MCP 記憶按需讀取
//
//	Scenario: memory_search 比對標題與內容、可篩標籤、新的在前、最多 20 筆
//	  Given 內容都提到 18:00 的 ProjectX 與部門記憶、別的話題一筆、再加 25 筆提到「大量」的記憶
//	  When 以 18:00 搜尋（有無標籤）、以空白搜尋、搜尋「大量」
//	  Then 帶標籤只列 ProjectX；不帶標籤列兩筆自己看得到的；空白回錯誤；超過 20 筆只回最新的 20 筆
//
// spectra-scenario: explicit-long-term-memory / memory_search matches content and filters by tag
func Test_MemoryTools_Search(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	own := memoryScope("1001", "")
	seed(t, repository,
		memory.Memory{Scope: own, Tag: "ProjectX", Title: "部署時間", Content: "週五 18:00"},
		memory.Memory{Tag: "部門", Title: "例會", Content: "每天 18:00"},
		memory.Memory{Scope: memoryScope("1001", "12"), Tag: "ProjectX", Content: "18:00 的別人的事"},
	)
	for range 25 {
		seed(t, repository, memory.Memory{Scope: own, Content: "大量"})
	}

	tagged := tools.Search(context.Background(), MemorySearchArguments{Keyword: " 18:00 ", Tag: "ProjectX", ChatID: "1001"})
	untagged := tools.Search(context.Background(), MemorySearchArguments{Keyword: "18:00", ChatID: "1001"})
	blank := tools.Search(context.Background(), MemorySearchArguments{Keyword: "  ", ChatID: "1001"})
	many := strings.Split(tools.Search(context.Background(), MemorySearchArguments{Keyword: "大量", ChatID: "1001"}), "\n")

	if tagged != "M-1 [ProjectX] 部署時間" || untagged != "M-2 [全域] [部門] 例會\nM-1 [ProjectX] 部署時間" {
		t.Fatalf("tagged = %q, untagged = %q", tagged, untagged)
	}
	if blank != "錯誤：keyword 不能是空的。" || len(many) != 20 || many[0] != "M-28 大量" || many[19] != "M-9 大量" {
		t.Fatalf("blank = %q, many = %q", blank, many)
	}
}

// Feature: MCP 記憶寫入
//
//	Scenario: 新增帶標題、標籤、有效期，附上相似記憶（含過期），不相干的不附
//	  Given 自己的過期記憶「ProjectX v2.2 部署時間」、一筆全域不相干記憶、別的話題的相似記憶
//	  When 新增「ProjectX v2.3 部署時間」，再新增不相干的一筆
//	  Then 第一次存下欄位並列出過期的那筆（標示已過期）、不列看不到的；第二次沒有相似行
//
// spectra-scenario: explicit-long-term-memory / Similar expired memory is reported on add
// spectra-scenario: explicit-long-term-memory / Unrelated memories are not reported
// spectra-scenario: explicit-long-term-memory / memory_add persists a thread-scoped row
func Test_MemoryTools_AddReportsSimilar(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	seed(t, repository,
		memory.Memory{Scope: memoryScope("1001", ""), Tag: "ProjectX", Title: "ProjectX v2.2 部署時間", Content: "舊的", ExpiresAt: pastDay},
		memory.Memory{Title: "稱呼老闆", Content: "稱呼老闆"},
		memory.Memory{Scope: memoryScope("1001", "12"), Tag: "ProjectX", Title: "ProjectX v2.1 部署時間", Content: "別人的"},
	)

	added := tools.Add(context.Background(), MemoryAddArguments{Content: "週五部署", Title: "ProjectX v2.3 部署時間", Tag: "ProjectX", ExpiresAt: futureDay, ChatID: "1001"})
	unrelated := tools.Add(context.Background(), MemoryAddArguments{Content: "喝水", Title: "記得喝水", ChatID: "1001"})
	refused := tools.Add(context.Background(), MemoryAddArguments{Content: "壞日期", ExpiresAt: "2026/12/12", ChatID: "1001"})

	want := "已新增長期記憶 M-4。\n相似：M-1 [ProjectX] ProjectX v2.2 部署時間（已過期）；同一件事請用 memory_update 更新舊的那筆並刪除重複"
	if added != want || unrelated != "已新增長期記憶 M-5。" || refused != "錯誤：有效期格式錯誤，請用 YYYY-MM-DD。" {
		t.Fatalf("added = %q, unrelated = %q, refused = %q", added, unrelated, refused)
	}
	stored, _ := repository.Get(context.Background(), 4)
	if stored.Title != "ProjectX v2.3 部署時間" || stored.Tag != "ProjectX" || stored.ExpiresAt != futureDay || !stored.Scope.Equal(memoryScope("1001", "")) {
		t.Fatalf("stored = %+v", stored)
	}
}

// Feature: MCP 記憶寫入
//
//	Scenario: memory_update 只改給了的欄位，空字串清除，內容不能清除
//	  Given 一筆有標題、標籤、有效期的記憶
//	  When 只給新有效期與空標籤，再什麼都不給、給空內容
//	  Then 有效期換新、標籤清掉、內容與標題不變；後兩次回錯誤
//
// spectra-scenario: explicit-long-term-memory / memory_update changes title, tag and expiry only
func Test_MemoryTools_UpdateFields(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	seed(t, repository, memory.Memory{Scope: memoryScope("1001", ""), Tag: "ProjectX", Title: "部署時間", Content: "週五部署", ExpiresAt: pastDay})

	updated := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: 1, Tag: pointerTo(""), ExpiresAt: pointerTo(futureDay), ChatID: "1001"})
	nothing := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: 1, ChatID: "1001"})
	cleared := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: 1, Content: pointerTo(""), ChatID: "1001"})

	stored, _ := repository.Get(context.Background(), 1)
	if updated != "已更新長期記憶 M-1：週五部署" || stored.Tag != "" || stored.ExpiresAt != futureDay || stored.Title != "部署時間" || stored.Content != "週五部署" {
		t.Fatalf("updated = %q, stored = %+v", updated, stored)
	}
	if nothing != "錯誤：至少要給一個要更新的欄位。" || cleared != "錯誤：記憶內容不能是空的。" {
		t.Fatalf("nothing = %q, cleared = %q", nothing, cleared)
	}
}
