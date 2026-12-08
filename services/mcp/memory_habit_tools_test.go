package mcp

import (
	"context"
	"slices"
	"testing"
	"time"

	"telebrain/domain/memory"
)

// Feature: agent 的記憶工具不能改習慣
//
//	Scenario: 新增標籤「習慣」、把記憶改成「習慣」、編輯、改掉標籤或刪除習慣記憶都被拒絕，記憶原樣
//	  Given 聊天 1001 的一般記憶與習慣記憶、一筆全域習慣
//	  When 從聊天 1001 呼叫 memory_add、memory_update、memory_remove
//	  Then 每次都回同一個拒絕訊息、沒有發布變更、三筆記憶不變
//
// spectra-scenario: habit-learning / Agent tools cannot write habits
func Test_MemoryTools_CannotWriteHabits(t *testing.T) {
	tools, repository, publisher := newMemoryTools()
	ctx, chat := context.Background(), "1001"
	scope := memory.Scope{ChatID: &chat}
	for _, stored := range []memory.Memory{
		{Content: "一般", Tag: "ProjectX", Scope: scope}, {Content: "本聊天的習慣", Tag: memory.TagHabit, Scope: scope}, {Content: "全域習慣", Tag: memory.TagHabit},
	} {
		if _, err := repository.Insert(ctx, stored, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := repository.ListAll(ctx)
	habit, padded, other, content := memory.TagHabit, " 習慣\n", "ProjectX", "改過"

	answers := []string{
		tools.Add(ctx, MemoryAddArguments{Content: "偷塞", Tag: habit, ChatID: "1001"}),
		tools.Add(ctx, MemoryAddArguments{Content: "偷塞", Tag: padded, ChatID: "1001"}),
		tools.Update(ctx, MemoryUpdateArguments{MemoryID: 1, Tag: &padded, ChatID: "1001"}),
		tools.Update(ctx, MemoryUpdateArguments{MemoryID: 2, Content: &content, ChatID: "1001"}),
		tools.Update(ctx, MemoryUpdateArguments{MemoryID: 2, Tag: &other, ChatID: "1001"}),
		tools.Update(ctx, MemoryUpdateArguments{MemoryID: 3, Content: &content, ChatID: "1001"}),
		tools.Remove(ctx, MemoryRemoveArguments{MemoryID: 2, ChatID: "1001"}),
		tools.Remove(ctx, MemoryRemoveArguments{MemoryID: 3, ChatID: "1001"}),
	}

	after, _ := repository.ListAll(ctx)
	if !slices.Equal(answers, slices.Repeat([]string{"錯誤：「習慣」記憶只能由擁有者採用提議，或在控制台的記憶頁修改。"}, len(answers))) {
		t.Fatalf("answers %q", answers)
	}
	if len(after) != len(before) || len(publisher.Topics()) != 0 || after[0].Tag != "ProjectX" || after[1].Content != "本聊天的習慣" ||
		after[1].Tag != memory.TagHabit || after[2].Content != "全域習慣" {
		t.Fatalf("memories %+v, published %v", after, publisher.Topics())
	}
}
