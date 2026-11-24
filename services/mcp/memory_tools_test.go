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
		command.NewRemoveMemory(repository, publisher), query.NewListVisibleMemories(repository), &recordingNotifier{},
	), repository, publisher
}

func newMemoryToolsWithNotifier() (*MemoryTools, *recordingNotifier) {
	repository, publisher, notifier := fake.NewMemories(), &todofake.Publisher{}, &recordingNotifier{}
	return NewMemoryTools(
		command.NewAddMemory(repository, publisher, time.Now), command.NewUpdateMemory(repository, publisher, time.Now),
		command.NewRemoveMemory(repository, publisher), query.NewListVisibleMemories(repository), notifier,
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
//	  Then 新增回「已新增長期記憶 #id：內容」並綁 (1001, 11) 且發布 memory；列表含全域（標示）與自己的、不含話題 12 與主聊天的；沒有可見記憶時回固定文字
func Test_MemoryTools_AddAndList(t *testing.T) {
	tools, repository, publisher := newMemoryTools()
	globalID, _ := repository.Insert(context.Background(), "全域規則", memory.Scope{}, time.Now())
	_, _ = repository.Insert(context.Background(), "話題 12 的事", memoryScope("1001", "12"), time.Now())

	added := tools.Add(context.Background(), MemoryAddArguments{Content: " 回覆要短 ", ChatID: "1001", ThreadID: "11"})
	mainAdded := tools.Add(context.Background(), MemoryAddArguments{Content: "主聊天的事", ChatID: "1001"})
	listed := tools.List(context.Background(), MemoryListArguments{ChatID: "1001", ThreadID: "11"})
	empty := tools.List(context.Background(), MemoryListArguments{ChatID: "9999"})

	if added != "已新增長期記憶 #3：回覆要短" || mainAdded != "已新增長期記憶 #4：主聊天的事" {
		t.Fatalf("added = %q, %q", added, mainAdded)
	}
	stored, _ := repository.Get(context.Background(), 3)
	if !stored.Scope.Equal(memoryScope("1001", "11")) {
		t.Fatalf("stored scope = %+v", stored.Scope)
	}
	wantList := fmt.Sprintf("#%d: [全域] 全域規則\n#3: 回覆要短", globalID)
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
func Test_MemoryTools_UpdateAndRemove_OwnScopeOnly(t *testing.T) {
	tools, repository, _ := newMemoryTools()
	globalID, _ := repository.Insert(context.Background(), "全域規則", memory.Scope{}, time.Now())
	ownID, _ := repository.Insert(context.Background(), "自己的", memoryScope("1001", "11"), time.Now())
	otherID, _ := repository.Insert(context.Background(), "別人的", memoryScope("1001", "12"), time.Now())

	for _, id := range []int64{globalID, otherID, 9999} {
		wantError := fmt.Sprintf("錯誤：找不到長期記憶 #%d。", id)
		if got := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: id, Content: "被改了", ChatID: "1001", ThreadID: "11"}); got != wantError {
			t.Fatalf("update #%d = %q", id, got)
		}
		if got := tools.Remove(context.Background(), MemoryRemoveArguments{MemoryID: id, ChatID: "1001", ThreadID: "11"}); got != wantError {
			t.Fatalf("remove #%d = %q", id, got)
		}
	}
	updated := tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: " 改過 ", ChatID: "1001", ThreadID: "11"})
	stored, _ := repository.Get(context.Background(), ownID)
	removed := tools.Remove(context.Background(), MemoryRemoveArguments{MemoryID: ownID, ChatID: "1001", ThreadID: "11"})

	if updated != fmt.Sprintf("已更新長期記憶 #%d：改過", ownID) || stored.Content != "改過" || !stored.Scope.Equal(memoryScope("1001", "11")) {
		t.Fatalf("update = %q, stored = %+v", updated, stored)
	}
	if removed != fmt.Sprintf("已刪除長期記憶 #%d。", ownID) {
		t.Fatalf("remove = %q", removed)
	}
	for _, id := range []int64{globalID, otherID} {
		if stored, err := repository.Get(context.Background(), id); err != nil || strings.Contains(stored.Content, "被改了") {
			t.Fatalf("memory #%d changed: %+v %v", id, stored, err)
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
		_, _ = repository.Insert(context.Background(), "已滿", memoryScope("1001", "11"), time.Now())
	}
	ownID, _ := repository.Insert(context.Background(), "自己的", memoryScope("1001", "12"), time.Now())

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "empty chat id", got: tools.Add(context.Background(), MemoryAddArguments{Content: "x"}), want: "錯誤：chat_id 不能是空的。"},
		{name: "blank content", got: tools.Add(context.Background(), MemoryAddArguments{Content: " ", ChatID: "1001", ThreadID: "12"}), want: "錯誤：記憶內容不能是空的。"},
		{name: "content too long", got: tools.Add(context.Background(), MemoryAddArguments{Content: tooLong, ChatID: "1001", ThreadID: "12"}), want: "錯誤：單筆記憶最多 1200 字。"},
		{name: "scope full", got: tools.Add(context.Background(), MemoryAddArguments{Content: "第 101 筆", ChatID: "1001", ThreadID: "11"}), want: "錯誤：長期記憶已達上限 100 筆，請先 memory_remove。"},
		{name: "update to blank", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: " ", ChatID: "1001", ThreadID: "12"}), want: "錯誤：記憶內容不能是空的。"},
		{name: "update too long", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: tooLong, ChatID: "1001", ThreadID: "12"}), want: "錯誤：單筆記憶最多 1200 字。"},
		{name: "update without chat", got: tools.Update(context.Background(), MemoryUpdateArguments{MemoryID: ownID, Content: "x"}), want: "錯誤：chat_id 不能是空的。"},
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
