package heartbeat_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	domain "telebrain/domain/heartbeat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/heartbeat"
)

type runnerFake struct {
	outcome   domain.Outcome
	prompts   []string
	briefings []bool
}

func (runner *runnerFake) RunHeartbeat(_ context.Context, turn domain.Turn) domain.Outcome {
	runner.prompts, runner.briefings = append(runner.prompts, turn.Prompt), append(runner.briefings, turn.Briefing)
	return runner.outcome
}

type fixture struct {
	heartbeat *heartbeat.Heartbeat
	runner    *runnerFake
	settings  *fake.Settings
	now       time.Time
	dir       string
}

// newFixture has the clock at 2026-11-22 14:30 in Asia/Taipei and the heartbeat enabled without active hours.
func newFixture(t *testing.T) *fixture {
	t.Helper()
	config := settingsdomain.NewFirstRunConfig()
	config.Heartbeat.Enabled = true
	f := &fixture{
		runner:   &runnerFake{outcome: domain.Silent},
		settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		now:      time.Date(2026, 11, 22, 14, 30, 0, 0, time.FixedZone("+08", 8*3600)),
		dir:      t.TempDir(),
	}
	f.heartbeat = &heartbeat.Heartbeat{Settings: f.settings, Runner: f.runner, Workdir: f.dir, Now: func() time.Time { return f.now }}
	return f
}

func (f *fixture) writeChecklist(t *testing.T, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, domain.File), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func activeHours(text string) *string { return &text }

// Feature: 心跳 tick
//
//	Scenario: 每個 tick 依設定、活躍時段與 HEARTBEAT.md 決定要不要叫醒大腦：停用、時段外、清單不存在或沒內容都略過，不呼叫 agent；其餘照清單組 prompt 跑一輪（go-heartbeat-followups: Heartbeat parity）
//	  Given 注入的時鐘（台北 14:30）、假的回合執行器
//	  When 依序 tick：停用、時段 09:00-10:00、時段 14:00-15:00 但清單不存在、清單只有標題、清單有一項
//	  Then 前四次分別是 Disabled、OutsideActiveHours、EmptyChecklist、EmptyChecklist，執行器沒被呼叫；最後一次 Ran，prompt 以 [heartbeat] 開頭並含清單項目
//
// spectra-scenario: heartbeat / Disabled heartbeat does nothing
func Test_Tick_DecidesFromTheSettingsTheHoursAndTheChecklist(t *testing.T) {
	f := newFixture(t)
	config := f.settings.Result.Config.Heartbeat

	disabled := config
	disabled.Enabled = false
	first, _ := f.heartbeat.Tick(t.Context(), disabled, f.now)
	config.ActiveHours = activeHours("09:00-10:00")
	second, _ := f.heartbeat.Tick(t.Context(), config, f.now)
	config.ActiveHours = activeHours("14:00-15:00")
	third, _ := f.heartbeat.Tick(t.Context(), config, f.now)
	f.writeChecklist(t, "# Heartbeat\n")
	fourth, _ := f.heartbeat.Tick(t.Context(), config, f.now)
	calledBefore := len(f.runner.prompts)
	f.writeChecklist(t, "# Heartbeat\n- check the deploy status\n")
	fifth, turn := f.heartbeat.Tick(t.Context(), config, f.now)

	if first != domain.Disabled || second != domain.OutsideActiveHours || third != domain.EmptyChecklist || fourth != domain.EmptyChecklist || calledBefore != 0 {
		t.Fatalf("ticks %v %v %v %v, runner called %d times", first, second, third, fourth, calledBefore)
	}
	if fifth != domain.Ran || turn != domain.Silent || len(f.runner.prompts) != 1 || !strings.HasPrefix(f.runner.prompts[0], "[heartbeat] ") || !strings.Contains(f.runner.prompts[0], "- check the deploy status") {
		t.Fatalf("fifth %v %v, prompts %q", fifth, turn, f.runner.prompts)
	}
}

// Feature: 心跳 tick
//
//	Scenario: 活躍時段一律以台灣時間換算；跨夜時段與結束時刻不含（remove-scheduler-timezone: Time zone is fixed to Taiwan time；go-heartbeat-followups: Heartbeat parity）
//	  Given 注入的時鐘（UTC 06:30，也就是台灣 14:30）與清單
//	  When 以時段 14:00-15:00、06:00-07:00（UTC 的同一時刻落在這段）、跨夜 22:00-06:00、14:00-14:30 tick
//	  Then 14:00-15:00 在時段內（Ran）；06:00-07:00 在時段外（不以 UTC 換算）；跨夜時段不含 14:30；結束時刻 14:30 不含（OutsideActiveHours）
func Test_Tick_ActiveHoursAreTaiwanTime(t *testing.T) {
	f := newFixture(t)
	f.writeChecklist(t, "- a\n")
	moment := f.now.UTC()
	config := f.settings.Result.Config.Heartbeat
	config.ActiveHours = activeHours("14:00-15:00")

	inside, _ := f.heartbeat.Tick(t.Context(), config, moment)
	config.ActiveHours = activeHours("06:00-07:00")
	inUTCHours, _ := f.heartbeat.Tick(t.Context(), config, moment)
	config.ActiveHours = activeHours("22:00-06:00")
	overnight, _ := f.heartbeat.Tick(t.Context(), config, moment)
	config.ActiveHours = activeHours("14:00-14:30")
	atEnd, _ := f.heartbeat.Tick(t.Context(), config, moment)

	if inside != domain.Ran || inUTCHours != domain.OutsideActiveHours || overnight != domain.OutsideActiveHours || atEnd != domain.OutsideActiveHours {
		t.Fatalf("ticks %v %v %v %v", inside, inUTCHours, overnight, atEnd)
	}
}

// Feature: 心跳 tick
//
//	Scenario: TickNow 每次重讀設定；讀不到設定時回對應狀態且不呼叫 agent；回合的結果原樣帶出（go-heartbeat-followups: Heartbeat parity）
//	  Given 注入的時鐘與清單；設定可被改成未存、讀取失敗；執行器回 Delivered 與 Busy
//	  When 呼叫 TickNow
//	  Then 設定未存與讀取失敗回 ConfigUnavailable；執行器沒被呼叫；正常時 Ticked＋Ran＋回合結果（Delivered、Busy）
func Test_TickNow_RereadsTheSettingsAndReportsTheTurn(t *testing.T) {
	f := newFixture(t)
	f.writeChecklist(t, "- a\n")

	f.runner.outcome = domain.Delivered
	delivered := f.heartbeat.TickNow(t.Context())
	f.runner.outcome = domain.Busy
	busy := f.heartbeat.TickNow(t.Context())
	called := len(f.runner.prompts)
	good := f.settings.Result
	f.settings.Result = settingsdomain.LoadResult{State: settingsdomain.LoadStateEmpty}
	unsaved := f.heartbeat.TickNow(t.Context())
	f.settings.Result, f.settings.LoadError = good, errors.New("database is locked")
	unreadable := f.heartbeat.TickNow(t.Context())
	f.settings.LoadError = nil

	if delivered != (domain.Result{Status: domain.Ticked, Tick: domain.Ran, Turn: domain.Delivered}) || busy != (domain.Result{Status: domain.Ticked, Tick: domain.Ran, Turn: domain.Busy}) {
		t.Fatalf("delivered %+v, busy %+v", delivered, busy)
	}
	if unsaved.Status != domain.ConfigUnavailable || unreadable.Status != domain.ConfigUnavailable || len(f.runner.prompts) != called {
		t.Fatalf("unsaved %+v, unreadable %+v, runner called %d times", unsaved, unreadable, len(f.runner.prompts))
	}
}

// Feature: 心跳 tick
//
//	Scenario: 測試觸發路由持有的 Handle 在大腦未啟動時回報沒有心跳，附掛後才可 tick，卸下後又沒有（go-heartbeat-followups: Heartbeat parity）
//	  Given 一個 Handle 與一個心跳
//	  When 附掛前、附掛後、卸下後 TickNow
//	  Then 只有附掛期間 running 為真，且結果與直接 tick 相同
func Test_Handle_TicksOnlyWhileAHeartbeatIsAttached(t *testing.T) {
	f := newFixture(t)
	f.writeChecklist(t, "- a\n")
	handle := heartbeat.NewHandle()

	_, before := handle.TickNow(t.Context())
	detach := handle.Attach(f.heartbeat)
	result, during := handle.TickNow(t.Context())
	detach()
	_, after := handle.TickNow(t.Context())

	if before || !during || after || result.Tick != domain.Ran {
		t.Fatalf("before %v, during %v (%+v), after %v", before, during, result, after)
	}
}
