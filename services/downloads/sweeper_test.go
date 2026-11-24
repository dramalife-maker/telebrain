package downloads_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/application/attachment/query"
	"telebrain/services/downloads"
)

// retentionSource answers with the next queued retention, repeating the last one.
type retentionSource struct {
	mutex   sync.Mutex
	periods []time.Duration
	err     error
}

func (source *retentionSource) Handle(context.Context) (time.Duration, error) {
	source.mutex.Lock()
	defer source.mutex.Unlock()
	if source.err != nil {
		return 0, source.err
	}
	period := source.periods[0]
	if len(source.periods) > 1 {
		source.periods = source.periods[1:]
	}
	return period, nil
}

// recordingCleaner remembers the retention of every cleanup and fails with err when set.
type recordingCleaner struct {
	mutex      sync.Mutex
	retentions []time.Duration
	err        error
}

func (cleaner *recordingCleaner) Handle(_ context.Context, retention time.Duration) (int, error) {
	cleaner.mutex.Lock()
	defer cleaner.mutex.Unlock()
	cleaner.retentions = append(cleaner.retentions, retention)
	return 0, cleaner.err
}

func (cleaner *recordingCleaner) calls() []time.Duration {
	cleaner.mutex.Lock()
	defer cleaner.mutex.Unlock()
	return append([]time.Duration(nil), cleaner.retentions...)
}

// Feature: 下載清理排程
//
//	Scenario: 每輪都重讀保留期限，設定變更在下一輪生效（go-attachments: Download retention cleanup parity）
//	  Given 保留期限依序為 168 小時、24 小時
//	  When 跑兩輪
//	  Then 清理依序收到 168 小時、24 小時
func Test_Sweeper_Sweep_ReadsRetentionEachRound(t *testing.T) {
	cleaner := &recordingCleaner{}
	sweeper := downloads.NewSweeper(&retentionSource{periods: []time.Duration{168 * time.Hour, 24 * time.Hour}}, cleaner)

	sweeper.Sweep(t.Context())
	sweeper.Sweep(t.Context())

	got := cleaner.calls()
	if len(got) != 2 || got[0] != 168*time.Hour || got[1] != 24*time.Hour {
		t.Fatalf("retentions = %v", got)
	}
}

// Feature: 下載清理排程
//
//	Scenario: 設定讀不到或清理失敗只略過這一輪（go-attachments: Download retention cleanup parity）
//	  Given 讀不到設定的來源；另一個清理會失敗的組合
//	  When 各跑一輪
//	  Then 前者沒有呼叫清理；後者呼叫了清理且不 panic
func Test_Sweeper_Sweep_FailuresSkipTheRound(t *testing.T) {
	skipped := &recordingCleaner{}
	failing := &recordingCleaner{err: errors.New("database is locked")}

	downloads.NewSweeper(&retentionSource{err: query.ErrNoSettings}, skipped).Sweep(t.Context())
	downloads.NewSweeper(&retentionSource{periods: []time.Duration{time.Hour}}, failing).Sweep(t.Context())

	if len(skipped.calls()) != 0 || len(failing.calls()) != 1 {
		t.Fatalf("skipped %v, failing %v", skipped.calls(), failing.calls())
	}
}

// Feature: 下載清理排程
//
//	Scenario: 服務啟動後立刻清一輪並依間隔重複，停止後不再清理（go-attachments: Download retention cleanup parity）
//	  Given 間隔 10 毫秒的服務
//	  When 啟動、等到至少三輪、停止，再等一段時間
//	  Then 停止後輪數不再增加
func Test_Service_Start_RunsRepeatedlyUntilStopped(t *testing.T) {
	cleaner := &recordingCleaner{}
	service := downloads.NewService(&retentionSource{periods: []time.Duration{time.Hour}}, cleaner)

	stop := service.Start(t.Context(), downloads.Options{PollInterval: 10 * time.Millisecond})
	deadline := time.Now().Add(5 * time.Second)
	for len(cleaner.calls()) < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	stop()
	stopped := len(cleaner.calls())
	time.Sleep(60 * time.Millisecond)

	if stopped < 3 || len(cleaner.calls()) != stopped {
		t.Fatalf("rounds at stop %d, later %d", stopped, len(cleaner.calls()))
	}
}

// Feature: 下載清理排程
//
//	Scenario: 上層 context 結束時一併停止（go-attachments: Download retention cleanup parity）
//	  Given 已啟動的服務與可取消的上層 context
//	  When 取消上層 context 後呼叫停止
//	  Then 停止立即返回
func Test_Service_Start_StopsWithParentContext(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	service := downloads.NewService(&retentionSource{periods: []time.Duration{time.Hour}}, &recordingCleaner{})
	stop := service.Start(parent, downloads.Options{PollInterval: time.Hour})

	cancel()
	finished := make(chan struct{})
	go func() {
		stop()
		close(finished)
	}()

	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not return after the parent context ended")
	}
}
