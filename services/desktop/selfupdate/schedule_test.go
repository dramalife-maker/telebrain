package selfupdate_test

import (
	"context"
	"testing"
	"time"

	"telebrain/services/desktop/selfupdate"
)

func (f *fixture) checks() int {
	f.github.mutex.Lock()
	defer f.github.mutex.Unlock()
	return f.github.checks
}

// waitChecks waits until GitHub was asked count times.
func (f *fixture) waitChecks(t *testing.T, count int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.checks() < count {
		if time.Now().After(deadline) {
			t.Fatalf("%d checks, want %d", f.checks(), count)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fixture) run(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		f.manager.Run(ctx, time.Millisecond, 10*time.Millisecond)
	}()
	t.Cleanup(func() {
		cancel()
		<-ended
	})
}

// Feature: 排程檢查
//
//	Scenario: 啟動後檢查一次，之後依間隔再檢查（desktop-self-update: Update check against GitHub stable releases）
//	  Given 自動檢查開
//	  When 排程執行
//	  Then 至少檢查三次，狀態是 available
func Test_Run_ChecksAgainAndAgain(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})

	f.run(t)
	f.waitChecks(t, 3)

	if status := f.manager.Status(t.Context()); status.State != selfupdate.StateAvailable {
		t.Fatalf("status %+v", status)
	}
}

// Feature: 排程檢查
//
//	Scenario: 關掉自動檢查時排程不檢查，手動仍可；打開後恢復（desktop-self-update: Update check against GitHub stable releases）
//	  Given 自動檢查關
//	  When 排程跑過多個間隔、手動檢查一次、再打開
//	  Then 排程期間沒有檢查；手動檢查一次有效；打開後又開始檢查
//
// spectra-scenario: desktop-self-update / Automatic check disabled
func Test_Run_DoesNotCheckWhileTurnedOff(t *testing.T) {
	f := newFixture(t, "0.16.0", &release{tag: "v0.16.1"})
	if err := f.manager.SetAutoCheck(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	f.run(t)
	time.Sleep(100 * time.Millisecond)
	scheduled := f.checks()
	manual := f.check(t)
	afterManual := f.checks()
	if err := f.manager.SetAutoCheck(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	f.waitChecks(t, afterManual+1)

	if scheduled != 0 || afterManual != 1 || manual.State != selfupdate.StateAvailable || manual.AutoCheck {
		t.Fatalf("scheduled %d, after manual %d, status %+v", scheduled, afterManual, manual)
	}
}

// Feature: 排程檢查
//
//	Scenario: dev 版號的排程立刻結束（desktop-self-update: Update check against GitHub stable releases）
//	  Given dev 版號
//	  When 排程執行
//	  Then 立刻返回，沒有檢查
func Test_Run_EndsForADevBuild(t *testing.T) {
	f := newFixture(t, "dev", &release{tag: "v0.16.1"})

	f.manager.Run(t.Context(), time.Millisecond, time.Millisecond)

	if f.checks() != 0 {
		t.Fatalf("%d checks", f.checks())
	}
}

// Test_CheckInterval_IsOneHour 驗證排程的自動檢查間隔是 1 小時（desktop-self-update: Hourly check）。
func Test_CheckInterval_IsOneHour(t *testing.T) {
	if selfupdate.CheckInterval != time.Hour {
		t.Fatalf("CheckInterval = %v, want 1h", selfupdate.CheckInterval)
	}
}
