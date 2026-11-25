package supervisor_test

import (
	"context"
	"sync"
	"testing"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/telegram"
)

// delayedStarters are the components the supervisor starts once the bot is verified; each one waits (bounded)
// for a greeting to be sent before it finishes starting, and records how many messages had been sent by then.
type delayedStarters struct {
	telegram *fakeTelegram

	mutex       sync.Mutex
	sentAtStart map[string]int
}

// greetingGrace is how long a delayed component waits to see a greeting; a component that finishes starting
// after it has seen a greeting was announced too early.
const greetingGrace = 300 * time.Millisecond

func (starters *delayedStarters) delayThenRecord(name string) {
	deadline := time.Now().Add(greetingGrace)
	for time.Now().Before(deadline) && len(starters.telegram.listSent()) == 0 {
		time.Sleep(2 * time.Millisecond)
	}
	starters.mutex.Lock()
	defer starters.mutex.Unlock()
	starters.sentAtStart[name] = len(starters.telegram.listSent())
}

func (starters *delayedStarters) recorded() map[string]int {
	starters.mutex.Lock()
	defer starters.mutex.Unlock()
	copied := map[string]int{}
	for name, count := range starters.sentAtStart {
		copied[name] = count
	}
	return copied
}

type delayedConversation struct{ starters *delayedStarters }

func (starter delayedConversation) Start(context.Context, settingsdomain.Config, *telegram.Client, string) func() {
	starter.starters.delayThenRecord("conversation")
	return func() {}
}

type delayedUserClient struct{ starters *delayedStarters }

func (starter delayedUserClient) Start(context.Context, func(ctx context.Context)) func() {
	starter.starters.delayThenRecord("user client")
	return func() {}
}

type delayedInbox struct{ starters *delayedStarters }

func (starter delayedInbox) Start(context.Context, settingsdomain.Config, *telegram.Client) func() {
	starter.starters.delayThenRecord("inbox")
	return func() {}
}

// Feature: 啟動順序
//
//	Scenario: 問候在所有元件附掛完成之後才送出（go-heartbeat-attach-before-ready: Heartbeat is attached before startup is announced）
//	  Given 一個 Telegram 假伺服器，大腦對話、使用者帳號、收件匣三個元件的啟動各自注入延遲（延遲期間若已看到問候就記下）
//	  When 進入 running
//	  Then 問候最終送出，且三個元件完成啟動時都還沒有任何訊息送出
func Test_Supervisor_GreetsOnlyAfterEveryComponentIsStarted(t *testing.T) {
	fake := newFakeTelegram(t, true)
	starters := &delayedStarters{telegram: fake, sentAtStart: map[string]int{}}
	instance := startSupervisorConversation(t, fake.server.URL, nil, nil, delayedUserClient{starters}, delayedConversation{starters}, delayedInbox{starters})
	startRunning(t, instance)

	deadline := time.Now().Add(waitTimeout)
	for len(fake.listSent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	if len(fake.listSent()) == 0 {
		t.Fatal("no greeting was sent")
	}
	sentAtStart := starters.recorded()
	for _, name := range []string{"conversation", "user client", "inbox"} {
		count, started := sentAtStart[name]
		if !started {
			t.Fatalf("%s did not start before the greeting: %v", name, sentAtStart)
		}
		if count != 0 {
			t.Fatalf("%s finished starting after %d message(s) were sent: %v", name, count, sentAtStart)
		}
	}
}
