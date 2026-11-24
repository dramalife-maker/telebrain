package conversation_test

import (
	"context"
	"sync"
	"testing"

	"telebrain/domain/memory"
	"telebrain/services/conversation"
)

type recordedNotice struct {
	kind    string
	content string
	chatID  string
}

type recordingTarget struct {
	mutex   sync.Mutex
	notices []recordedNotice
}

func (target *recordingTarget) record(kind, content string, scope memory.Scope) {
	target.mutex.Lock()
	defer target.mutex.Unlock()
	chatID := ""
	if scope.ChatID != nil {
		chatID = *scope.ChatID
	}
	target.notices = append(target.notices, recordedNotice{kind: kind, content: content, chatID: chatID})
}

func (target *recordingTarget) NotifyMemoryAdded(_ context.Context, content string, scope memory.Scope) {
	target.record("added", content, scope)
}

func (target *recordingTarget) NotifyMemoryUpdated(_ context.Context, content string, scope memory.Scope) {
	target.record("updated", content, scope)
}

func (target *recordingTarget) list() []recordedNotice {
	target.mutex.Lock()
	defer target.mutex.Unlock()
	return append([]recordedNotice(nil), target.notices...)
}

// Feature: 長期記憶通知轉送
//
//	Scenario: 轉送給目前的大腦，沒有大腦或已卸下時什麼都不做（go-agent-switch-notify: Memory notification parity）
//	  Given 一個通知轉送器，未接上大腦時送出一則通知；接上大腦後送出新增與更新；卸下後再送一則
//	  When 等待轉送完成
//	  Then 未接上與卸下後不會有人收到也不會當機；接上期間收到的通知依序帶有內容與範圍
func Test_MemoryNotifier_AttachDetach(t *testing.T) {
	notifier := conversation.NewMemoryNotifier()
	target := &recordingTarget{}
	chat := "1001"

	notifier.Added(t.Context(), "before", memory.Scope{})
	detach := notifier.Attach(target)
	notifier.Added(t.Context(), "一", memory.Scope{ChatID: &chat})
	notifier.Updated(t.Context(), "二", memory.Scope{})
	notifier.Wait()
	detach()
	notifier.Added(t.Context(), "after", memory.Scope{})
	notifier.Wait()

	got := target.list()
	if len(got) != 2 {
		t.Fatalf("notices = %+v", got)
	}
	byContent := map[string]recordedNotice{got[0].content: got[0], got[1].content: got[1]}
	if byContent["一"] != (recordedNotice{kind: "added", content: "一", chatID: "1001"}) || byContent["二"] != (recordedNotice{kind: "updated", content: "二"}) {
		t.Fatalf("notices = %+v", got)
	}
}
