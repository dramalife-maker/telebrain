package todosync_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/domain/todo"
	service "telebrain/services/todosync"
)

// switchFake is the feature switch of the sync loop; every read is signalled on reads.
type switchFake struct {
	mutex   sync.Mutex
	enabled bool
	err     error
	reads   chan struct{}
}

func newSwitch(enabled bool, err error) *switchFake {
	return &switchFake{enabled: enabled, err: err, reads: make(chan struct{}, 1024)}
}

func (fake *switchFake) Enabled(context.Context) (bool, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	select {
	case fake.reads <- struct{}{}:
	default:
	}
	return fake.enabled, fake.err
}

func (fake *switchFake) turnOn() {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.enabled, fake.err = true, nil
}

// rounds waits until the loop has read the switch count more times; the round of an earlier read is over by then.
func (fake *switchFake) rounds(t *testing.T, count int) {
	t.Helper()
	for range count {
		select {
		case <-fake.reads:
		case <-time.After(10 * time.Second):
			t.Fatal("the loop did not reach the next round")
		}
	}
}

// countedRefresher counts the option refreshes of the loop.
type countedRefresher struct {
	mutex sync.Mutex
	count int
}

func (refresher *countedRefresher) RefreshAll(context.Context) {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()
	refresher.count++
}

func (refresher *countedRefresher) total() int {
	refresher.mutex.Lock()
	defer refresher.mutex.Unlock()
	return refresher.count
}

func startLoop(t *testing.T, f *fixture) (stop func()) {
	t.Helper()
	stop = service.NewService(f.deps, service.NewRunner()).Start(t.Context(), service.Options{Initial: time.Millisecond, Hour: time.Millisecond})
	t.Cleanup(stop)
	return stop
}

// Feature: 外部同步總開關
//
//	Scenario: 開關關著時每一輪都不抓選項、不呼叫任何連接器工具；打開後下一輪推送關閉期間建立的待辦（todo-sync-feature-toggle: Disabled sync does not run）
//	  Given 開關關閉、一個啟用的連接器、一則開關關著時建立的待辦
//	  When 同步迴圈跑過數輪，然後打開開關
//	  Then 打開前沒有任何遠端呼叫與選項抓取；打開後 create_task 收到那則待辦
//
// spectra-scenario: todo-sync-feature-toggle / Round skipped while off
// spectra-scenario: todo-sync-feature-toggle / Resumes when turned on
func Test_Runner_SkipsRoundsWhileOffAndPushesAfterTurnedOn(t *testing.T) {
	f := newFixture()
	f.addConnector(nil)
	f.addTodo(1, "關閉時建立", todo.StatusOpen, `{"assignee":"小明"}`)
	feature, refresher := newSwitch(false, nil), &countedRefresher{}
	f.deps.Switch, f.deps.Options = feature, refresher
	stop := startLoop(t, f)

	feature.rounds(t, 3)
	callsWhileOff, refreshesWhileOff := f.remote.total(), refresher.total()
	feature.turnOn()
	feature.rounds(t, 3)
	stop()

	if callsWhileOff != 0 || refreshesWhileOff != 0 {
		t.Fatalf("while off: %d remote calls, %d option refreshes", callsWhileOff, refreshesWhileOff)
	}
	if created := f.remote.named("create_task"); len(created) != 1 || created[0].arguments["name"] != "關閉時建立" || refresher.total() == 0 {
		t.Fatalf("after turning on: create_task %+v, %d option refreshes", created, refresher.total())
	}
}

// Feature: 外部同步總開關
//
//	Scenario: 讀不到開關時跳過該輪（todo-sync-feature-toggle: Disabled sync does not run）
//	  Given 讀開關回錯誤（即使回傳值為開啟），以及沒有提供開關的服務
//	  When 同步迴圈跑過數輪
//	  Then 沒有任何遠端呼叫與選項抓取
func Test_Runner_SkipsTheRoundWhenTheSwitchCannotBeRead(t *testing.T) {
	unreadable := newSwitch(true, errors.New("database is locked"))
	testCases := []struct {
		name    string
		feature *switchFake
	}{{"read fails", unreadable}, {"no switch", nil}}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			f := newFixture()
			f.addConnector(nil)
			f.addTodo(1, "不推送", todo.StatusOpen, `{"assignee":"小明"}`)
			refresher := &countedRefresher{}
			f.deps.Options = refresher
			if testCase.feature != nil {
				f.deps.Switch = testCase.feature
			}
			stop := startLoop(t, f)

			if testCase.feature != nil {
				testCase.feature.rounds(t, 3)
			} else {
				time.Sleep(50 * time.Millisecond)
			}
			stop()

			if f.remote.total() != 0 || refresher.total() != 0 {
				t.Fatalf("%d remote calls, %d option refreshes", f.remote.total(), refresher.total())
			}
		})
	}
}
