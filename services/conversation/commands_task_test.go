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

// recordingTopicSession records the /close and /task calls the commands hand to the brain.
type recordingTopicSession struct{ calls []string }

func (session *recordingTopicSession) CloseTopic(_ context.Context, chatID string, threadID *string) string {
	session.calls = append(session.calls, "close:"+chatID+"/"+threadText(threadID))
	return "已關閉 topic。"
}

func (session *recordingTopicSession) OpenTask(_ context.Context, chatID, description string, agent *string) string {
	selected := "-"
	if agent != nil {
		selected = *agent
	}
	session.calls = append(session.calls, "task:"+chatID+"/"+selected+"/"+description)
	return "已在目前聊天開了新 topic。"
}

func newTopicRunner(t *testing.T) (*Commands, *recordingTopicSession) {
	t.Helper()
	repository, publisher, session := memoryfake.NewMemories(), &todofake.Publisher{}, &recordingTopicSession{}
	runner := NewCommands(&recordingReloader{}, &recordingSwitcher{}, nil, session, []string{"a2", "a1"}, &recordingChanges{},
		memorycommand.NewAddMemory(repository, publisher, time.Now), memorycommand.NewUpdateMemory(repository, publisher, time.Now),
		memorycommand.NewRemoveMemory(repository, publisher), memoryquery.NewListVisibleMemories(repository), ProjectCommands{})
	return runner, session
}

// Feature: /close 指令執行
//
//	Scenario: 無參數的 /close 交給大腦處理目前的 thread，帶參數回用法（go-task-close-topics: Close command parity）
//	  Given 一個指令執行器
//	  When 在話題 42 送 /close、在主聊天送 /close、再送 /close now
//	  Then 前兩個以該訊息的 chat 與 thread 呼叫大腦並回其結果；帶參數的回 /close 用法且不呼叫大腦
func Test_Commands_Close(t *testing.T) {
	runner, session := newTopicRunner(t)

	topic := runner.Run(t.Context(), topicMessage("/close", "42"))
	general := runner.Run(t.Context(), topicMessage("/close", ""))
	usage := runner.Run(t.Context(), topicMessage("/close now", "42"))

	if topic != "已關閉 topic。" || general != "已關閉 topic。" || usage != command.CloseUsage {
		t.Fatalf("replies = %q, %q, %q", topic, general, usage)
	}
	if len(session.calls) != 2 || session.calls[0] != "close:1001/42" || session.calls[1] != "close:1001/" {
		t.Fatalf("calls = %v", session.calls)
	}
}

// Feature: /task 指令執行
//
//	Scenario: 合法的 --agent 與說明交給大腦開 topic，無效或停用的 agent 回用法且不開 topic（go-task-close-topics: Task command parity）
//	  Given 啟用的 agent a1、a2
//	  When 送 /task 說明、/task --agent a2 說明、/task（沒有說明）、/task --agent nope 說明、/task --agent
//	  Then 前三個以該訊息的 chat、agent 與說明呼叫大腦（無 --agent 為預設）並回其結果；後兩個回含排序後可用 agent 的用法且不呼叫大腦
func Test_Commands_Task(t *testing.T) {
	runner, session := newTopicRunner(t)

	plain := runner.Run(t.Context(), topicMessage("/task 幫 alpha 修登入", ""))
	withAgent := runner.Run(t.Context(), topicMessage("/task --agent a2 幫 alpha 修登入", ""))
	bare := runner.Run(t.Context(), topicMessage("/task", ""))
	unknown := runner.Run(t.Context(), topicMessage("/task --agent nope 做事", ""))
	missing := runner.Run(t.Context(), topicMessage("/task --agent", ""))

	usage := command.TaskUsage([]string{"a1", "a2"})
	if plain != "已在目前聊天開了新 topic。" || withAgent != "已在目前聊天開了新 topic。" || bare != "已在目前聊天開了新 topic。" {
		t.Fatalf("replies = %q, %q, %q", plain, withAgent, bare)
	}
	if len(session.calls) != 3 || session.calls[0] != "task:1001/-/幫 alpha 修登入" || session.calls[1] != "task:1001/a2/幫 alpha 修登入" || session.calls[2] != "task:1001/-/" {
		t.Fatalf("calls = %v", session.calls)
	}
	if unknown != usage || missing != usage {
		t.Fatalf("usage replies = %q, %q, want %q", unknown, missing, usage)
	}
}
