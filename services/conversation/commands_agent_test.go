package conversation

import (
	"context"
	"testing"
	"time"

	memorycommand "telebrain/application/memory/command"
	memoryquery "telebrain/application/memory/query"
	memoryfake "telebrain/application/memory/unit_test/fake"
	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/domain/command"
)

type recordingSwitcher struct{ calls []string }

func (switcher *recordingSwitcher) SwitchAgent(_ context.Context, chatID string, threadID *string, name string) string {
	thread := ""
	if threadID != nil {
		thread = *threadID
	}
	switcher.calls = append(switcher.calls, chatID+"/"+thread+"/"+name)
	return "已切換到 agent " + name + " 並重建 session。"
}

func newRunnerWithSwitcher(t *testing.T) (*Commands, *recordingSwitcher) {
	t.Helper()
	repository, publisher, switcher := memoryfake.NewMemories(), &todofake.Publisher{}, &recordingSwitcher{}
	runner := NewCommands(&recordingReloader{}, switcher, nil, nil, []string{"a2", "a1"}, &recordingChanges{},
		memorycommand.NewAddMemory(repository, publisher, time.Now), memorycommand.NewUpdateMemory(repository, publisher, time.Now),
		memorycommand.NewRemoveMemory(repository, publisher), memoryquery.NewListVisibleMemories(repository), ProjectCommands{})
	return runner, switcher
}

// Feature: /agent 指令執行
//
//	Scenario: 已啟用的名稱切換目前的 chat 與 thread，其餘回用法且不切換（go-agent-switch-notify: Agent switch parity）
//	  Given 啟用的 agent a1、a2
//	  When 在話題 11 送 /agent a2、在主聊天送 /agent a1，再送 /agent nope、/agent、/agent a1 a2
//	  Then 前兩個以該訊息的 chat 與 thread 呼叫切換並回其結果；後三個都回含可用 agent 的用法（名稱排序）且沒有呼叫切換
func Test_Commands_Agent(t *testing.T) {
	runner, switcher := newRunnerWithSwitcher(t)

	topic := runner.Run(t.Context(), topicMessage("/agent a2", "11"))
	main := runner.Run(t.Context(), topicMessage("/agent a1", ""))
	unknown := runner.Run(t.Context(), topicMessage("/agent nope", ""))
	missing := runner.Run(t.Context(), topicMessage("/agent", ""))
	extra := runner.Run(t.Context(), topicMessage("/agent a1 a2", ""))

	usage := command.AgentUsage([]string{"a1", "a2"})
	if topic != "已切換到 agent a2 並重建 session。" || main != "已切換到 agent a1 並重建 session。" {
		t.Fatalf("switch replies = %q, %q", topic, main)
	}
	if len(switcher.calls) != 2 || switcher.calls[0] != "1001/11/a2" || switcher.calls[1] != "1001//a1" {
		t.Fatalf("switch calls = %v", switcher.calls)
	}
	if unknown != usage || missing != usage || extra != usage {
		t.Fatalf("usage replies = %q, %q, %q, want %q", unknown, missing, extra, usage)
	}
}
