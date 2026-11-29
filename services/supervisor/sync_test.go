package supervisor_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/event"
	"telebrain/domain/todo"
	"telebrain/domain/todosync"
	todosyncservice "telebrain/services/todosync"
)

// recordingSync is a SyncStarter that records starts and stops in order and how many loops run at once.
type recordingSync struct {
	mutex   sync.Mutex
	events  []string
	active  int
	maximum int
}

func (starter *recordingSync) Start(context.Context, todosyncservice.Options) func() {
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	starter.active++
	starter.maximum = max(starter.maximum, starter.active)
	starter.events = append(starter.events, "start")
	return func() {
		starter.mutex.Lock()
		defer starter.mutex.Unlock()
		starter.active--
		starter.events = append(starter.events, "stop")
	}
}

func (starter *recordingSync) snapshot() ([]string, int) {
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	return append([]string(nil), starter.events...), starter.maximum
}

func (starter *recordingSync) waitFor(t *testing.T, want ...string) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if events, _ := starter.snapshot(); strings.Join(events, ",") == strings.Join(want, ",") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	events, _ := starter.snapshot()
	t.Fatalf("sync events %v, want %v", events, want)
}

// startRunning applies a complete configuration from setup mode and returns the base URL of running mode.
func startRunning(t *testing.T, instance *harness) string {
	t.Helper()
	setupBase := instance.waitSetupBase(t)
	port := reservePort(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(port))
	requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	instance.waitMode(t, base, "running")
	return base
}

// Feature: 待辦同步由 supervisor 管理
//
//	Scenario: 同步在 Telegram 連線之前就啟動，Telegram 連不上時行程結束，同步也隨之停止（go-sync-decouple: Todo sync runs without Telegram）
//	  Given getMe 失敗（且卡住直到放行）的 Bot API 與同步啟動器
//	  When 設定並 apply
//	  Then getMe 還沒回覆時同步已啟動（start）；放行後 Run 回傳 getMe 錯誤，同步停止（stop）
func Test_Supervisor_StartsTheSyncBeforeTelegram_AndStopsItWhenRunEnds(t *testing.T) {
	telegram := newFakeTelegram(t, false)
	telegram.holdGetMe = make(chan struct{})
	starter := &recordingSync{}
	instance := startSupervisorSync(t, telegram.server.URL, nil, starter)
	setupBase := instance.waitSetupBase(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(reservePort(t)))
	requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)

	starter.waitFor(t, "start")
	close(telegram.holdGetMe)

	select {
	case err := <-instance.runResult:
		if err == nil || !strings.Contains(err.Error(), "getMe") {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after getMe failed")
	}
	starter.waitFor(t, "start", "stop")
}

// Feature: 待辦同步由 supervisor 管理
//
//	Scenario: 套用設定時舊的同步停止、新的同步啟動，兩者不並行；取消後同步停止（go-sync-decouple: Todo sync runs without Telegram）
//	  Given 執行中的 supervisor 與同步啟動器
//	  When 在 running 模式再 apply 一次、再取消
//	  Then 事件依序為 start、stop、start、stop；同時最多一個同步在跑；Run 乾淨結束
func Test_Supervisor_RestartsTheSyncWhenSettingsAreApplied_WithoutOverlap(t *testing.T) {
	starter := &recordingSync{}
	// a slow greeting: the sync has started long before running mode is ready
	slow := newFakeTelegram(t, true)
	slow.sendDelay = 300 * time.Millisecond
	instance := startSupervisorSync(t, slow.server.URL, nil, starter)
	base := startRunning(t, instance)
	starter.waitFor(t, "start")

	applied := requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	starter.waitFor(t, "start", "stop", "start")
	waitForRunningLoop(t, instance, base)
	instance.cancel()

	select {
	case err := <-instance.runResult:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after cancel")
	}
	starter.waitFor(t, "start", "stop", "start", "stop")
	if _, maximum := starter.snapshot(); !applied.OK || maximum != 1 {
		t.Fatalf("applied %v, loops at once %d", applied, maximum)
	}
}

// emptyStore serves the few reads of a sync run over an empty database; any other call fails the test by panicking.
type emptyStore struct {
	todosync.ConnectorStore
	todosync.SettingsStore
	todosync.LinkStore
}

func (emptyStore) List(context.Context) ([]todosync.Connector, error) { return nil, nil }
func (emptyStore) Settings(context.Context) (todosync.Settings, error) {
	return todosync.Settings{IntervalHours: 3}, nil
}
func (emptyStore) Links(context.Context) (map[todosync.LinkKey]todosync.Link, error) { return nil, nil }
func (emptyStore) PendingTodos(context.Context) ([]todo.Todo, error)                 { return nil, nil }

type emptyTypes struct{}

func (emptyTypes) List(context.Context) ([]todo.Type, error) { return nil, nil }

type discardEvents struct{}

func (discardEvents) Publish(event.Topic) {}

// Feature: 待辦同步由 supervisor 管理
//
//	Scenario: Telegram 還沒連上（對話服務還沒啟動）時手動觸發同步就成功；停止後回未啟動（go-sync-decouple: Todo sync runs without Telegram）
//	  Given 真正的同步服務與 Runner，getMe 卡住的 Bot API
//	  When 在 running 模式、getMe 還沒回覆時觸發同步，等同步跑完；取消後再觸發
//	  Then 第一次觸發成功（不是未就緒），此時對話還沒開始輪詢；取消後觸發回 ErrNotReady
func Test_Supervisor_ManualSyncWorksBeforeTelegramIsConnected(t *testing.T) {
	telegram := newFakeTelegram(t, true)
	telegram.holdGetMe = make(chan struct{})
	runner := todosyncservice.NewRunner()
	store := emptyStore{}
	service := todosyncservice.NewService(todosyncservice.Dependencies{
		Connectors: store, Settings: store, Types: emptyTypes{}, Links: store, Publisher: discardEvents{},
	}, runner)
	instance := startSupervisorSync(t, telegram.server.URL, nil, service)
	setupBase := instance.waitSetupBase(t)
	requestJSON[okBody](t, instance, http.MethodPut, setupBase+"/settings/api/config", buildSettingsConfig(reservePort(t)))
	requestJSON[okBody](t, instance, http.MethodPost, setupBase+"/settings/api/apply", nil)

	triggered := todosync.ErrNotReady
	deadline := time.Now().Add(waitTimeout)
	for triggered != nil && time.Now().Before(deadline) {
		if triggered = runner.Trigger(); triggered != nil {
			time.Sleep(20 * time.Millisecond)
		}
	}
	for runner.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	polledBefore := telegram.countMethod("getUpdates")
	close(telegram.holdGetMe)
	instance.cancel()
	select {
	case <-instance.runResult:
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop after cancel")
	}
	after := runner.Trigger()

	if triggered != nil || polledBefore != 0 || after != todosync.ErrNotReady {
		t.Fatalf("trigger before Telegram: %v, getUpdates then %d, trigger after stop: %v", triggered, polledBefore, after)
	}
}
