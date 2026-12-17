package usage_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/domain/usage"
	usageservice "telebrain/services/usage"

	"pkg/taipei"
)

// storeFake records the cut-offs it was asked to prune before, failing the first fails times.
type storeFake struct {
	usage.Repository
	cutoffs []time.Time
	fails   int
}

func (fake *storeFake) Prune(_ context.Context, before time.Time) (int64, error) {
	fake.cutoffs = append(fake.cutoffs, before)
	if len(fake.cutoffs) <= fake.fails {
		return 0, errors.New("locked")
	}
	return 3, nil
}

// Feature: AI 用量保留 90 天
//
//	Scenario: 啟動一分鐘後清第一次，之後每 24 小時一次；每次刪 90 天前結束的；失敗下次再試
//	  Given 現在是 12 月 17 日 17:40，第一次清理會失敗
//	  When 執行到第三次等待時停下
//	  Then 等了 1 分鐘、24 小時、24 小時；清了兩次，兩次的界線都是 9 月 18 日 17:40
//
// spectra-scenario: ai-usage / Old rows are pruned
func Test_Pruner_PrunesAfterAMinuteThenDaily(t *testing.T) {
	now := time.Date(2026, 12, 17, 17, 40, 0, 0, taipei.Location)
	store := &storeFake{fails: 1}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var waits []time.Duration
	wait := func(delay time.Duration) <-chan time.Time {
		waits = append(waits, delay)
		fired := make(chan time.Time, 1)
		if len(waits) == 3 {
			cancel()
			return fired
		}
		fired <- now
		return fired
	}

	usageservice.NewPruner(store).WithClock(func() time.Time { return now }, wait).Run(ctx)

	want := []time.Duration{time.Minute, 24 * time.Hour, 24 * time.Hour}
	if len(waits) != len(want) || waits[0] != want[0] || waits[1] != want[1] || waits[2] != want[2] {
		t.Fatalf("waits %v, want %v", waits, want)
	}
	cutoff := time.Date(2026, 9, 18, 17, 40, 0, 0, taipei.Location)
	if len(store.cutoffs) != 2 || !store.cutoffs[0].Equal(cutoff) || !store.cutoffs[1].Equal(cutoff) {
		t.Fatalf("cutoffs %v, want two at %v", store.cutoffs, cutoff)
	}
}
