package brain_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"telebrain/services/brain"
)

// recordingTopics is a chat.TopicManager that notes the topics it ends.
type recordingTopics struct {
	mutex    sync.Mutex
	closed   []string
	closeErr error
}

func (topics *recordingTopics) CloseThread(_ context.Context, chatID, threadID string) error {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	if topics.closeErr != nil {
		return topics.closeErr
	}
	topics.closed = append(topics.closed, chatID+"/"+threadID)
	return nil
}

func (topics *recordingTopics) snapshot() []string {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	return append([]string(nil), topics.closed...)
}

type closeFixture struct {
	*fixture
	topics    *recordingTopics
	deleteErr error
}

// Handle deletes session records from the fixture, or fails with its deleteErr.
func (fixture *closeFixture) Handle(ctx context.Context, chatID string, threadID *string) error {
	if fixture.deleteErr != nil {
		return fixture.deleteErr
	}
	return fixture.sessions.Delete(ctx, chatID, threadID)
}

func newCloseFixture(t *testing.T, mutate func(*brain.Options)) *closeFixture {
	t.Helper()
	result := &closeFixture{topics: &recordingTopics{}}
	result.fixture = newFixture(t, func(options *brain.Options) {
		options.Topics, options.SessionDeleter = result.topics, result
		if mutate != nil {
			mutate(options)
		}
	})
	return result
}

func (fixture *closeFixture) sessionCount() int {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return len(fixture.backend.sessions)
}

func (fixture *closeFixture) sessionClosed(index int) bool {
	fixture.backend.mutex.Lock()
	defer fixture.backend.mutex.Unlock()
	return fixture.backend.sessions[index].closed
}

// Feature: /close
//
//	Scenario: 關閉有 live session 的 topic：關 Telegram topic、關 session、刪紀錄，之後的訊息開新 session 而不是 resume（go-task-close-topics: Close command parity）
//	  Given 話題 42 有 live session 與紀錄
//	  When CloseTopic，再於同一話題送訊息
//	  Then 回「已關閉 topic（thread=42）。」；Telegram topic 42 被結束；舊 session 被關閉、紀錄消失；新訊息開新 session（沒有 resume）
func Test_Brain_CloseTopic_ClosesSessionAndDeletesRecord(t *testing.T) {
	fixture := newCloseFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))

	reply := fixture.brain.CloseTopic(t.Context(), "1001", &topic)

	closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	if reply != "已關閉 topic（thread=42）。" || len(closed) != 1 || closed[0] != "1001/42" || !fixture.sessionClosed(0) || record != nil {
		t.Fatalf("reply %q, closed %v, session closed %v, record %+v", reply, closed, fixture.sessionClosed(0), record)
	}
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping after close", &topic))
	if len(fixture.backend.resumed) != 0 || fixture.sessionCount() != 2 {
		t.Fatalf("resumed %v, sessions %d", fixture.backend.resumed, fixture.sessionCount())
	}
}

// Feature: /close
//
//	Scenario: General 與 home 被拒，Telegram 與紀錄都不動（go-task-close-topics: Close command parity）
//	  Given 主場 topic 11 與主聊天都有 session
//	  When 在沒有 thread 的位置與在 home topic 呼叫 CloseTopic
//	  Then 前者回 /close 用法、後者回「不可關閉主場（General／home thread）。」；沒有結束任何 Telegram topic，紀錄與 session 都還在
func Test_Brain_CloseTopic_RefusesGeneralAndHome(t *testing.T) {
	home := int64(11)
	fixture := newCloseFixture(t, func(options *brain.Options) { options.HomeThreadID = &home })
	homeThread := "11"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &homeThread))

	general := fixture.brain.CloseTopic(t.Context(), "1001", nil)
	atHome := fixture.brain.CloseTopic(t.Context(), "1001", &homeThread)

	closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &homeThread)
	if general != "用法：/close（必須在非 home 的 topic 內下，無參數）" || atHome != "不可關閉主場（General／home thread）。" {
		t.Fatalf("replies = %q, %q", general, atHome)
	}
	if len(closed) != 0 || record == nil || fixture.sessionClosed(0) {
		t.Fatalf("closed %v, record %+v, session closed %v", closed, record, fixture.sessionClosed(0))
	}
}

// Feature: /close
//
//	Scenario: 忙碌的 topic 先取消回合再關閉（go-task-close-topics: Close command parity）
//	  Given 話題 42 的回合卡住，直到收到 cancel 才結束
//	  When 呼叫 CloseTopic
//	  Then agent 收到 cancel；回合結束後才結束 Telegram topic 並回「已關閉 topic」；紀錄消失，不會被結束中的回合重新寫回
func Test_Brain_CloseTopic_BusyTurnIsCancelledFirst(t *testing.T) {
	fixture := newCloseFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	release, started := make(chan struct{}), make(chan struct{})
	fixture.backend.mutex.Lock()
	fixture.backend.onCancel = func() { close(release) }
	fixture.backend.script = func(ctx context.Context, _ *fakeSession, prompt string) error {
		if strings.Contains(prompt, "slow work") {
			close(started)
			<-release
		}
		return nil
	}
	fixture.backend.mutex.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = fixture.brain.Handle(t.Context(), chatMessage("slow work", &topic))
	}()
	<-started

	reply := fixture.brain.CloseTopic(t.Context(), "1001", &topic)
	<-done

	closed := fixture.topics.snapshot()
	record, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	if reply != "已關閉 topic（thread=42）。" || len(closed) != 1 || record != nil {
		t.Fatalf("reply %q, closed %v, record %+v", reply, closed, record)
	}
}

// Feature: /close 失敗
//
//	Scenario: Telegram 結束 topic 失敗時保留 session 與紀錄；刪紀錄失敗時回部分成功文字（go-task-close-topics: Close command parity）
//	  Given 話題 42 有 session
//	  When 結束 topic 失敗；之後結束成功但刪紀錄失敗
//	  Then 前者回「關閉 topic 失敗：…」，session 沒被關、紀錄還在；後者回「topic 已在 Telegram 關閉，但刪除 session 失敗：…」且 session 已關閉
func Test_Brain_CloseTopic_Failures(t *testing.T) {
	fixture := newCloseFixture(t, nil)
	topic := "42"
	_ = fixture.brain.Handle(t.Context(), chatMessage("ping", &topic))
	fixture.topics.closeErr = errors.New("telegram boom")

	telegramFailure := fixture.brain.CloseTopic(t.Context(), "1001", &topic)
	keptRecord, _ := fixture.sessions.Get(t.Context(), "1001", &topic)
	keptOpen := !fixture.sessionClosed(0)
	fixture.topics.closeErr = nil
	fixture.deleteErr = errors.New("delete boom")
	deleteFailure := fixture.brain.CloseTopic(t.Context(), "1001", &topic)

	if telegramFailure != "關閉 topic 失敗：telegram boom" || keptRecord == nil || !keptOpen {
		t.Fatalf("telegram failure %q, record %+v, open %v", telegramFailure, keptRecord, keptOpen)
	}
	if deleteFailure != "topic 已在 Telegram 關閉，但刪除 session 失敗：delete boom" || !fixture.sessionClosed(0) {
		t.Fatalf("delete failure %q, closed %v", deleteFailure, fixture.sessionClosed(0))
	}
}
