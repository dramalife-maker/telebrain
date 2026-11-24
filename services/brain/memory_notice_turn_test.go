package brain_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/agent"
	"telebrain/domain/memory"
	"telebrain/services/conversation"
)

const noticeOutput = "通知回應"

func promptCount(fixture *fixture, marker string) int {
	count := 0
	for _, prompt := range fixture.backend.snapshotPrompts() {
		if strings.Contains(prompt, marker) {
			count++
		}
	}
	return count
}

// Feature: 長期記憶通知
//
//	Scenario: 使用者回合進行中的通知等回合結束才送，通知回合的輸出不會送到 Telegram（go-agent-switch-notify: Memory notification parity）
//	  Given 使用者的回合卡住不放；agent 對通知回合會串流「通知回應」並用 send_message 排一則回覆
//	  When 回合進行中觸發記憶通知，之後放行使用者的回合
//	  Then 回合進行中 agent 沒收到通知；回合結束後才收到；使用者收到的回覆只有自己回合的「user-reply」；通知回合排的回覆被丟棄，relay 沒有殘留
func Test_Brain_NotifyMemory_DuringUserTurn_WaitsAndStaysSilent(t *testing.T) {
	fixture := newFixture(t, nil)
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	fixture.backend.script = func(_ context.Context, active *fakeSession, prompt string) error {
		switch {
		case strings.Contains(prompt, "[chat_id=1001"):
			fixture.relay.Put("1001", nil, "user-reply", "plain")
			once.Do(func() { close(started) })
			<-release
		case strings.HasPrefix(prompt, "新增長期記憶"):
			active.options.OnEvent(agent.Event{Kind: agent.EventText, Text: noticeOutput})
			fixture.relay.Put("1001", nil, "通知排的回覆", "plain")
		}
		return nil
	}
	handled, notified := make(chan struct{}), make(chan struct{})
	go func() {
		_ = fixture.brain.Handle(t.Context(), message("ping"))
		close(handled)
	}()
	<-started

	go func() {
		fixture.brain.NotifyMemoryAdded(t.Context(), "喜歡簡短回覆", memory.Scope{})
		close(notified)
	}()
	time.Sleep(200 * time.Millisecond)
	duringTurn := promptCount(fixture, "新增長期記憶")
	close(release)
	<-handled
	<-notified

	if duringTurn != 0 || promptCount(fixture, "新增長期記憶：喜歡簡短回覆") != 1 {
		t.Fatalf("notices during the turn %d, after %d", duringTurn, promptCount(fixture, "新增長期記憶：喜歡簡短回覆"))
	}
	operations := fixture.messenger.operations()
	for _, operation := range operations {
		if strings.Contains(operation.text, "通知") {
			t.Fatalf("the notice turn reached Telegram: %+v", operation)
		}
	}
	if last := operations[len(operations)-1]; last.kind != "edit" || last.text != "user-reply" {
		t.Fatalf("operations = %+v", operations)
	}
	if reply, isLeft := fixture.relay.Pop("1001", nil); isLeft {
		t.Fatalf("a queued reply is left behind: %+v", reply)
	}
}

// Feature: 長期記憶通知
//
//	Scenario: agent 在自己的回合內新增記憶不會死鎖，通知在回合結束後送出（go-agent-switch-notify: Memory notification parity）
//	  Given 通知轉送器接上大腦；agent 在使用者回合內（像呼叫 memory_add 那樣）要求轉送器發出通知
//	  When 使用者送出訊息
//	  Then 這一則訊息正常處理完畢（沒有卡住）；等轉送完成後，通知出現在使用者訊息之後
func Test_Brain_NotifyMemory_FromInsideTurn_DoesNotDeadlock(t *testing.T) {
	fixture := newFixture(t, nil)
	notifier := conversation.NewMemoryNotifier()
	detach := notifier.Attach(fixture.brain)
	defer detach()
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "[chat_id=1001") {
			notifier.Added(ctx, "喜歡簡短回覆", memory.Scope{})
			fixture.relay.Put("1001", nil, "pong", "plain")
		}
		return nil
	}
	handled := make(chan error, 1)
	go func() { handled <- fixture.brain.Handle(t.Context(), message("ping")) }()

	select {
	case err := <-handled:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the turn is stuck")
	}
	notifier.Wait()

	prompts := fixture.backend.snapshotPrompts()
	userAt, noticeAt := -1, -1
	for index, prompt := range prompts {
		if strings.Contains(prompt, "[chat_id=1001") {
			userAt = index
		}
		if prompt == "新增長期記憶：喜歡簡短回覆" {
			noticeAt = index
		}
	}
	if userAt < 0 || noticeAt <= userAt {
		t.Fatalf("prompt order: user at %d, notice at %d in %q", userAt, noticeAt, prompts)
	}
	if last := fixture.messenger.operations(); last[len(last)-1].text != "pong" {
		t.Fatalf("operations = %+v", last)
	}
}
