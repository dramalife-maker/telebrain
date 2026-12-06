package supervisor_test

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"

	settingsdomain "telebrain/domain/settings"
	"telebrain/services/supervisor"
)

// seederRecorder is the interest feed seeder that notes every call and whether startup had completed by then.
type seederRecorder struct {
	mutex    sync.Mutex
	state    *supervisor.State
	calls    int
	complete []bool
	groups   []int64
	err      error
}

func (seeder *seederRecorder) Handle(_ context.Context, config settingsdomain.Config) error {
	seeder.mutex.Lock()
	defer seeder.mutex.Unlock()
	seeder.calls++
	seeder.complete = append(seeder.complete, seeder.state.Snapshot().StartupComplete)
	seeder.groups = append(seeder.groups, config.Chat.GroupID)
	return seeder.err
}

func (seeder *seederRecorder) waitCalls(t *testing.T, want int) {
	t.Helper()
	for deadline := time.Now().Add(waitTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		seeder.mutex.Lock()
		calls := seeder.calls
		seeder.mutex.Unlock()
		if calls >= want {
			return
		}
	}
	t.Fatalf("the seeder was called %d times, want %d", seeder.calls, want)
}

// Feature: 預設排程「興趣動態」的觸發時機
//
//	Scenario: running 模式啟動完成後檢查一次，之後每次套用設定（重新啟動 running 模式）再檢查一次；檢查失敗只記日誌，不影響啟動
//	  Given 已存設定的 supervisor，假的建立器第一次回錯誤
//	  When 啟動、等啟動完成、再套用設定
//	  Then 建立器被呼叫兩次，每次都在啟動完成之後、帶主聊天設定；失敗的那次不影響啟動完成
//
// spectra-scenario: schedule-management / Created once after setup
func Test_Supervisor_AsksToSeedTheInterestFeedWhenRunningModeStarts(t *testing.T) {
	config := buildSettingsConfig(reservePort(t))
	telegram := newFakeTelegram(t, true)
	seeder := &seederRecorder{err: errors.New("database is locked")}
	instance := startSupervisorBuilt(t, telegram.server.URL, &config, nil, nil, nil, nil, nil, func(dependencies *supervisor.Dependencies) {
		seeder.state = dependencies.State
		dependencies.InterestFeed = seeder
	})
	base := "http://127.0.0.1:" + strconv.Itoa(int(config.MCP.Port))

	instance.waitMode(t, base, "running")
	started := waitStartupComplete(t, instance, base)
	seeder.waitCalls(t, 1)
	seeder.mutex.Lock()
	seeder.err = nil
	seeder.mutex.Unlock()
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	seeder.waitCalls(t, 2)

	seeder.mutex.Lock()
	defer seeder.mutex.Unlock()
	if !started.StartupComplete || len(seeder.complete) < 2 || !seeder.complete[0] || !seeder.complete[1] || seeder.groups[0] != config.Chat.GroupID {
		t.Fatalf("status %+v, startup complete at the calls %v, groups %v", started, seeder.complete, seeder.groups)
	}
}
