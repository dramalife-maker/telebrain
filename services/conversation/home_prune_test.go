package conversation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/domain/homemessage"
	studioservice "telebrain/services/studio"
)

// prunedHome records the prunes of the owner messages; the first one fails.
type prunedHome struct {
	mutex  sync.Mutex
	before []time.Time
}

func (home *prunedHome) Record(_ context.Context, message homemessage.Message) (homemessage.Message, error) {
	return message, nil
}

func (home *prunedHome) Prune(_ context.Context, before time.Time) (int64, error) {
	home.mutex.Lock()
	defer home.mutex.Unlock()
	home.before = append(home.before, before)
	if len(home.before) == 1 {
		return 0, errors.New("db busy")
	}
	return 1, nil
}

func (home *prunedHome) all() []time.Time {
	home.mutex.Lock()
	defer home.mutex.Unlock()
	return append([]time.Time(nil), home.before...)
}

// Feature: 主場訊息
//
//	Scenario: 主場訊息的清理自己跑、不靠工作室：啟動 1 分鐘後清 7 天前的，之後每 24 小時一次；一次失敗下一次照樣清
//	  Given 主場訊息的儲存，第一次清理失敗
//	  When 等待依序到期兩次
//	  Then 等的時間是 1 分鐘、24 小時；兩次都清 7 天前的
//
// spectra-scenario: home-message-ids / Old owner message is removed
func Test_RunHomePrune_PrunesOnItsOwn(t *testing.T) {
	home := &prunedHome{}
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	waits := make(chan time.Duration, 4)
	fire := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runHomePrune(ctx, home, func() time.Time { return now }, func(delay time.Duration) <-chan time.Time {
			waits <- delay
			return fire
		})
	}()

	if delay := <-waits; delay != studioservice.FirstPrune {
		t.Fatalf("first wait %s", delay)
	}
	fire <- now
	if delay := <-waits; delay != studioservice.PruneInterval {
		t.Fatalf("second wait %s", delay)
	}
	fire <- now
	<-waits
	cancel()
	<-done

	want := now.AddDate(0, 0, -7)
	if before := home.all(); len(before) != 2 || !before[0].Equal(want) || !before[1].Equal(want) {
		t.Errorf("pruned before %v, want twice %v", before, want)
	}
}
