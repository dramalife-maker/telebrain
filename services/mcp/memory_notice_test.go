package mcp

import (
	"context"
	"testing"

	"telebrain/domain/memory"
)

type memoryNotice struct {
	kind    string
	content string
	scope   memory.Scope
}

// recordingNotifier remembers the notices the memory tools send.
type recordingNotifier struct{ notices []memoryNotice }

func (notifier *recordingNotifier) Added(_ context.Context, content string, scope memory.Scope) {
	notifier.notices = append(notifier.notices, memoryNotice{"added", content, scope})
}

func (notifier *recordingNotifier) Updated(_ context.Context, content string, scope memory.Scope) {
	notifier.notices = append(notifier.notices, memoryNotice{"updated", content, scope})
}

// Feature: MCP 記憶通知
//
//	Scenario: 新增與修改成功後通知，失敗不通知（go-agent-switch-notify: Memory notification parity）
//	  Given 記憶工具與一個記錄通知的通知器
//	  When 以聊天室 1001 話題 11 memory_add「 回覆要短 」、memory_update 該筆、再以空內容 memory_add 與修改不存在的 id
//	  Then 成功的新增通知「回覆要短」帶 (1001, 11) 範圍、成功的修改通知新內容帶該筆的範圍；兩個失敗都沒有通知
func Test_MemoryTools_NotifyAfterSuccessOnly(t *testing.T) {
	tools, notifier := newMemoryToolsWithNotifier()

	added := tools.Add(t.Context(), MemoryAddArguments{Content: " 回覆要短 ", ChatID: "1001", ThreadID: "11"})
	updated := tools.Update(t.Context(), MemoryUpdateArguments{MemoryID: 1, Content: pointerTo("回覆要很短"), ChatID: "1001", ThreadID: "11"})
	blank := tools.Add(t.Context(), MemoryAddArguments{Content: "  ", ChatID: "1001"})
	missing := tools.Update(t.Context(), MemoryUpdateArguments{MemoryID: 99, Content: pointerTo("x"), ChatID: "1001"})

	if added != "已新增長期記憶 M-1。" || updated != "已更新長期記憶 M-1：回覆要很短" || blank == "" || missing == "" {
		t.Fatalf("replies = %q %q %q %q", added, updated, blank, missing)
	}
	want := []memoryNotice{
		{"added", "回覆要短", memoryScope("1001", "11")},
		{"updated", "回覆要很短", memoryScope("1001", "11")},
	}
	if len(notifier.notices) != len(want) {
		t.Fatalf("notices = %+v", notifier.notices)
	}
	for index := range want {
		if notifier.notices[index].kind != want[index].kind || notifier.notices[index].content != want[index].content || !notifier.notices[index].scope.Equal(want[index].scope) {
			t.Fatalf("notice %d = %+v, want %+v", index, notifier.notices[index], want[index])
		}
	}
}
