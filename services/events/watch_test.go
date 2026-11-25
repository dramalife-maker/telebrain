package events_test

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"telebrain/domain/event"
	"telebrain/services/events"
)

// fakeState is a mutable fingerprint source whose reads are counted.
type fakeState struct {
	value atomic.Value
	reads atomic.Int64
}

func newFakeState(initial string) *fakeState {
	state := &fakeState{}
	state.value.Store(initial)
	return state
}

func (state *fakeState) set(value string) { state.value.Store(value) }

func (state *fakeState) source(topic event.Topic) events.Source {
	return events.Source{Topic: topic, Fingerprint: func(context.Context) string {
		state.reads.Add(1)
		return state.value.Load().(string)
	}}
}

// Feature: 控制台即時事件
//
//	Scenario: 有連線時只在狀態有變化才發（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 有一條事件串，status、brain、logs 三個來源
//	  When 第一次檢查、無變化的檢查、只改 brain 後的檢查、再無變化的檢查
//	  Then 第一次三個主題各發一次；無變化不發；只改 brain 只發 brain
func Test_Watcher_Check_PublishesOnlyChangedTopics(t *testing.T) {
	status, brain, logs := newFakeState("s1"), newFakeState("b1"), newFakeState("l1")
	recorded := &recordingPublisher{}
	watcher := events.NewWatcher(recorded, func() bool { return true },
		status.source(event.TopicStatus), brain.source(event.TopicBrain), logs.source(event.TopicLogs))
	ctx := t.Context()

	watcher.Check(ctx)
	first := recorded.take()
	watcher.Check(ctx)
	unchanged := recorded.take()
	brain.set("b2")
	watcher.Check(ctx)
	brainChanged := recorded.take()
	watcher.Check(ctx)
	settled := recorded.take()

	if want := []event.Topic{event.TopicBrain, event.TopicLogs, event.TopicStatus}; !slices.Equal(first, want) {
		t.Fatalf("first check published %v, want %v", first, want)
	}
	if len(unchanged) != 0 || len(settled) != 0 {
		t.Fatalf("checks without a change published %v and %v", unchanged, settled)
	}
	if want := []event.Topic{event.TopicBrain}; !slices.Equal(brainChanged, want) {
		t.Fatalf("brain change published %v, want %v", brainChanged, want)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 沒有連線時不檢查，連線後補發離線期間的變化（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 一個已檢查過一次的 watcher，之後所有事件串都關閉
//	  When 來源改變後檢查數次，再有一條事件串開啟並檢查
//	  Then 沒有連線時來源沒被讀取也沒發布；連線後第一次檢查發布變化的主題
func Test_Watcher_Check_SkipsWhileNoStreamIsOpen(t *testing.T) {
	logs := newFakeState("l1")
	recorded := &recordingPublisher{}
	var isOpen atomic.Bool
	isOpen.Store(true)
	watcher := events.NewWatcher(recorded, isOpen.Load, logs.source(event.TopicLogs))
	ctx := t.Context()
	watcher.Check(ctx)
	recorded.take()
	readsWhileOpen := logs.reads.Load()

	isOpen.Store(false)
	logs.set("l2")
	watcher.Check(ctx)
	watcher.Check(ctx)
	idleReads, idlePublished := logs.reads.Load()-readsWhileOpen, recorded.take()
	isOpen.Store(true)
	watcher.Check(ctx)
	reconnected := recorded.take()

	if idleReads != 0 || len(idlePublished) != 0 {
		t.Fatalf("idle checks read the source %d times and published %v", idleReads, idlePublished)
	}
	if want := []event.Topic{event.TopicLogs}; !slices.Equal(reconnected, want) {
		t.Fatalf("first check after reconnecting published %v, want %v", reconnected, want)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 每次時鐘滴答檢查一次，時鐘結束即停止（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 由測試餵時鐘的 watcher.Run 與一條事件串
//	  When 送出四次滴答，logs 在第二與第三次滴答之間改變，然後取消
//	  Then 第一次檢查發布 logs（首次基準），改變後共發布 logs 一次；四次滴答各檢查一次；Run 隨取消結束
func Test_Watcher_Run_ChecksOncePerTick(t *testing.T) {
	logs := newFakeState("l1")
	recorded := &recordingPublisher{}
	watcher := events.NewWatcher(recorded, func() bool { return true }, logs.source(event.TopicLogs))
	ctx, cancel := context.WithCancel(t.Context())
	ticks := make(chan time.Time)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		watcher.Run(ctx, ticks)
	}()

	ticks <- time.Time{}
	ticks <- time.Time{} // taken only after the first check returned
	afterBaseline := recorded.take()
	logs.set("l2")
	ticks <- time.Time{}
	ticks <- time.Time{}
	afterChange := recorded.take()
	cancel()
	<-finished

	if want := []event.Topic{event.TopicLogs}; !slices.Equal(afterBaseline, want) {
		t.Fatalf("published before the change = %v, want %v", afterBaseline, want)
	}
	if want := []event.Topic{event.TopicLogs}; !slices.Equal(afterChange, want) {
		t.Fatalf("published after the change = %v, want %v", afterChange, want)
	}
	if got := logs.reads.Load(); got != 4 {
		t.Fatalf("source read %d times for 4 ticks", got)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 時鐘關閉時 Run 結束
//	  Given 由測試餵時鐘的 watcher.Run
//	  When 關閉時鐘通道
//	  Then Run 返回
func Test_Watcher_Run_StopsWhenTicksClose(t *testing.T) {
	watcher := events.NewWatcher(&recordingPublisher{}, func() bool { return true })
	ticks := make(chan time.Time)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		watcher.Run(t.Context(), ticks)
	}()

	close(ticks)
	<-finished
}
