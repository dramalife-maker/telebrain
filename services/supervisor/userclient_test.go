package supervisor_test

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/userclient"
)

// recordingUserClient is a UserClientStarter that records its starts and stops and keeps the alert it was given.
type recordingUserClient struct {
	mutex  sync.Mutex
	events []string
	alert  func(ctx context.Context)
}

func (starter *recordingUserClient) Start(_ context.Context, alert func(ctx context.Context)) func() {
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	starter.events = append(starter.events, "start")
	starter.alert = alert
	return func() {
		starter.mutex.Lock()
		defer starter.mutex.Unlock()
		starter.events = append(starter.events, "stop")
	}
}

func (starter *recordingUserClient) snapshot() (string, func(ctx context.Context)) {
	starter.mutex.Lock()
	defer starter.mutex.Unlock()
	return strings.Join(starter.events, ","), starter.alert
}

func (starter *recordingUserClient) waitFor(t *testing.T, want string) func(ctx context.Context) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if events, alert := starter.snapshot(); events == want {
			return alert
		}
		time.Sleep(20 * time.Millisecond)
	}
	events, _ := starter.snapshot()
	t.Fatalf("user client events %q, want %q", events, want)
	return nil
}

// Feature: 使用者帳號收訊由 supervisor 管理
//
//	Scenario: Telegram 連上後啟動收訊，套用設定時先停再啟、取消時停止；失效告警送到主場（go-user-client: Long-lived receive produces observed messages）
//	  Given 執行中的 supervisor 與 user-client 啟動器
//	  When 進入 running、再 apply 一次、呼叫它收到的 alert、取消
//	  Then 事件依序為 start、stop、start、stop；告警訊息文字為 AlertSessionLost 並送到設定的主場 chat；Run 乾淨結束
func Test_Supervisor_StartsTheUserClientAfterTelegram_AndRoutesItsAlertHome(t *testing.T) {
	// a slow greeting: the receive task has started long before running mode is ready
	telegram := newFakeTelegram(t, true)
	telegram.sendDelay = 300 * time.Millisecond
	starter := &recordingUserClient{}
	instance := startSupervisorFull(t, telegram.server.URL, nil, nil, starter)
	base := startRunning(t, instance)
	alert := starter.waitFor(t, "start")

	alert(t.Context())
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	starter.waitFor(t, "start,stop,start")
	waitForRunningLoop(t, instance, base)
	instance.cancel()

	select {
	case err := <-instance.runResult:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(waitTimeout):
		t.Fatal("Run did not stop")
	}
	starter.waitFor(t, "start,stop,start,stop")
	alerts := 0
	for _, sent := range telegram.listSent() {
		if sent.Text == userclient.AlertSessionLost {
			alerts++
		}
	}
	if alerts != 1 {
		t.Fatalf("alerts sent: %d (%v)", alerts, telegram.listSent())
	}
}
