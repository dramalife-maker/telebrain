package conversation

import (
	"context"
	"testing"
	"time"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/memory"
)

type announcedChange struct {
	kind    string
	content string
	scope   memory.Scope
}

// recordingChanges remembers the memory changes the /remember command announces.
type recordingChanges struct{ changes []announcedChange }

func (recorder *recordingChanges) Added(_ context.Context, content string, scope memory.Scope) {
	recorder.changes = append(recorder.changes, announcedChange{"added", content, scope})
}

func (recorder *recordingChanges) Updated(_ context.Context, content string, scope memory.Scope) {
	recorder.changes = append(recorder.changes, announcedChange{"updated", content, scope})
}

func newRunnerWithChanges(t *testing.T) (*Commands, *recordingChanges) {
	t.Helper()
	repository, publisher, changes := memoryfake.NewMemories(), &todofake.Publisher{}, &recordingChanges{}
	runner := NewCommands(&recordingReloader{}, &recordingSwitcher{}, nil, nil, nil, changes,
		memorycommand.NewAddMemory(repository, publisher, time.Now), memorycommand.NewUpdateMemory(repository, publisher, time.Now),
		memorycommand.NewRemoveMemory(repository, publisher), memoryquery.NewListVisibleMemories(repository), ProjectCommands{})
	return runner, changes
}

// Feature: /remember 的記憶通知
//
//	Scenario: 新增與修改成功後通知，範圍與內容比照 Rust 版（go-agent-switch-notify: Memory notification parity）
//	  Given 聊天室 1001 話題 11 的 /remember
//	  When 依序 add（限定範圍）、add --global、update 第一筆、update 不存在的 id、add 空內容
//	  Then 限定範圍的新增通知帶 (1001, 11)；全域新增通知帶全域範圍；修改通知帶該筆儲存的範圍與新內容；兩個失敗都沒有通知
func Test_Commands_Remember_AnnouncesChanges(t *testing.T) {
	runner, changes := newRunnerWithChanges(t)

	runner.Run(t.Context(), topicMessage("/remember add 回覆要短", "11"))
	runner.Run(t.Context(), topicMessage("/remember add --global 喜歡簡短", "11"))
	runner.Run(t.Context(), topicMessage("/remember update 1 回覆要很短", "11"))
	runner.Run(t.Context(), topicMessage("/remember update 99 不存在", "11"))
	runner.Run(t.Context(), topicMessage("/remember add ", "11"))

	chatID, threadID := "1001", "11"
	want := []announcedChange{
		{"added", "回覆要短", memory.Scope{ChatID: &chatID, ThreadID: &threadID}},
		{"added", "喜歡簡短", memory.Scope{}},
		{"updated", "回覆要很短", memory.Scope{ChatID: &chatID, ThreadID: &threadID}},
	}
	if len(changes.changes) != len(want) {
		t.Fatalf("changes = %+v", changes.changes)
	}
	for index := range want {
		got := changes.changes[index]
		if got.kind != want[index].kind || got.content != want[index].content || !got.scope.Equal(want[index].scope) {
			t.Fatalf("change %d = %+v, want %+v", index, got, want[index])
		}
	}
}
