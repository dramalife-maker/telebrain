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
	"telebrain/domain/hometopic"
)

// recordingTopicSession records the /close calls the commands hand to the brain.
type recordingTopicSession struct{ calls []string }

func (session *recordingTopicSession) CloseTopic(_ context.Context, chatID string, threadID *string) string {
	session.calls = append(session.calls, "close:"+chatID+"/"+threadText(threadID))
	return "已關閉 topic。"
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

// Feature: /close 指令執行
//
//	Scenario: 主場主題拒絕 /close，大腦不會被叫到；主聊天照舊交給大腦
//	  Given 主場分成主題
//	  When 在「收件匣」與主聊天各送 /close
//	  Then 前者回不可關閉主場、沒有呼叫大腦；後者交給大腦
//
// spectra-scenario: configurable-home-thread / Home topic rejects /close
func Test_Commands_Close_RefusesAHomeTopic(t *testing.T) {
	runner, session := newTopicRunner(t)
	inInbox, inMain := topicMessage("/close", ""), topicMessage("/close", "")
	inInbox.HomeTopic, inMain.HomeTopic = hometopic.Inbox, hometopic.Main

	refused := runner.Run(t.Context(), inInbox)
	calls := len(session.calls)
	runner.Run(t.Context(), inMain)

	if refused != command.CloseHomeRejected || calls != 0 || len(session.calls) != 1 {
		t.Fatalf("reply %q, calls %d then %v", refused, calls, session.calls)
	}
}
