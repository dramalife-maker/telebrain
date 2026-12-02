package modelcatalog

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// waitForWaiters returns once n callers have joined the run of key.
func waitForWaiters(t *testing.T, group *flights, key string, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		group.mutex.Lock()
		running, isRunning := group.running[key]
		joined := isRunning && running.waiters == n
		group.mutex.Unlock()
		if joined {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d callers did not join the run of %s", n, key)
		}
		time.Sleep(time.Millisecond)
	}
}

// Feature: 模型清單
//
//	Scenario: 同一個 key 同時要求只跑一次工作，每個要求都拿到那次的結果；不同 key 互不等待（profile-model-catalog: CLI-backed profiles refresh their model lists from the CLI）
//	  Given 工作會卡住直到放行；一個呼叫已在跑，另外 7 個同 key 的呼叫已加入等待
//	  When 另一個 key 的呼叫在卡住期間執行，再放行
//	  Then 另一個 key 在卡住期間就完成；同 key 的工作只跑一次，8 個呼叫都拿到它的錯誤；放行後同 key 的下一個呼叫會再跑一次
func Test_Flights_OneRunPerKey(t *testing.T) {
	var group flights
	release, started := make(chan struct{}), make(chan struct{}, 1)
	var runs atomic.Int32
	failure := errors.New("the run failed")
	slow := func(context.Context) error {
		runs.Add(1)
		started <- struct{}{}
		<-release
		return failure
	}
	errs := make([]error, 8)
	var callers sync.WaitGroup
	callers.Go(func() { errs[0] = group.do(t.Context(), "codex", slow) })
	<-started
	for index := 1; index < len(errs); index++ {
		callers.Go(func() { errs[index] = group.do(t.Context(), "codex", slow) })
	}
	waitForWaiters(t, &group, "codex", 7)

	other := group.do(t.Context(), "cursor", func(context.Context) error { return nil })
	close(release)
	callers.Wait()
	again := group.do(t.Context(), "codex", func(context.Context) error { return nil })

	if other != nil || runs.Load() != 1 || again != nil {
		t.Fatalf("other %v, runs %d, again %v", other, runs.Load(), again)
	}
	for index, err := range errs {
		if !errors.Is(err, failure) {
			t.Fatalf("caller %d got %v", index, err)
		}
	}
}

// Feature: 模型清單
//
//	Scenario: 呼叫端放棄等待不會中止進行中的工作，工作拿到的 context 不帶呼叫端的取消
//	  Given 工作卡住直到放行，呼叫端的 context 在工作進行中被取消
//	  When 取消後放行
//	  Then 呼叫端回自己的 context 錯誤；工作照樣跑完，且收到的 context 沒有被取消
func Test_Flights_CallerGivingUpDoesNotStopTheRun(t *testing.T) {
	var group flights
	release, started, finished := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	ctx, cancel := context.WithCancel(t.Context())
	result := make(chan error, 1)
	go func() {
		result <- group.do(ctx, "agy", func(work context.Context) error {
			close(started)
			<-release
			finished <- work.Err()
			return nil
		})
	}()
	<-started

	cancel()
	err := <-result
	close(release)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("caller got %v", err)
	}
	if workErr := <-finished; workErr != nil {
		t.Fatalf("the run's context was cancelled: %v", workErr)
	}
}
