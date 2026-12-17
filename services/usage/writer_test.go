package usage_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/usage"
	usageservice "telebrain/services/usage"
)

// recordFake stores the kinds it was given; a write waits for release when it is set, and a kind in failing fails.
type recordFake struct {
	usage.Repository
	mutex   sync.Mutex
	kinds   []string
	release chan struct{}
	failing string
}

func (fake *recordFake) Record(_ context.Context, run usage.Run) error {
	if fake.release != nil {
		<-fake.release
	}
	if run.Kind == fake.failing {
		return errors.New("database is locked")
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.kinds = append(fake.kinds, run.Kind)
	return nil
}

func (fake *recordFake) stored() []string {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]string(nil), fake.kinds...)
}

// Feature: AI 用量在背景寫入
//
//	Scenario: 寫入卡住時，記一筆馬上返回，由背景依序寫進去
//	  Given 資料庫的寫入卡住
//	  When 記一筆 chat 回合
//	  Then Record 立刻成功返回；放行後背景寫進 chat
//
// spectra-scenario: ai-usage / Storage failure does not fail the turn
func Test_Writer_RecordReturnsBeforeTheWrite(t *testing.T) {
	store := &recordFake{release: make(chan struct{})}
	writer := usageservice.NewWriter(store)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		writer.Run(ctx)
	}()

	returned := make(chan error, 1)
	go func() { returned <- writer.Record(t.Context(), usage.Run{Kind: "chat"}) }()
	select {
	case err := <-returned:
		if err != nil {
			t.Fatalf("Record = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Record waited for the database")
	}
	close(store.release)
	deadline := time.Now().Add(time.Second)
	for len(store.stored()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if got := store.stored(); len(got) != 1 || got[0] != "chat" {
		t.Fatalf("stored %v, want [chat]", got)
	}
}

// Feature: AI 用量在背景寫入
//
//	Scenario: 結束時把排隊中的寫完；隊伍滿了就拒收；寫入失敗記 Warn、後面照寫
//	  Given 背景還沒開始寫，隊伍排了 QueueSize 筆，其中第 2 筆寫入會失敗
//	  When 再記一筆，然後在已結束的 context 上跑 Run
//	  Then 多的那筆得到 ErrQueueFull；Run 寫完其餘的才返回；失敗那筆有一行 Warn「ai run not stored」
//
// spectra-scenario: ai-usage / Storage failure does not fail the turn
func Test_Writer_DrainsTheQueueWhenItStops(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	store := &recordFake{failing: "broken"}
	writer := usageservice.NewWriter(store)
	for index := range usageservice.QueueSize {
		kind := "chat"
		if index == 1 {
			kind = "broken"
		}
		if err := writer.Record(t.Context(), usage.Run{Kind: kind}); err != nil {
			t.Fatalf("Record %d = %v", index, err)
		}
	}

	if err := writer.Record(t.Context(), usage.Run{Kind: "chat"}); !errors.Is(err, usageservice.ErrQueueFull) {
		t.Fatalf("Record on a full queue = %v, want ErrQueueFull", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	writer.Run(ctx)

	if got := len(store.stored()); got != usageservice.QueueSize-1 {
		t.Fatalf("stored %d rows, want %d", got, usageservice.QueueSize-1)
	}
	if text := logs.String(); strings.Count(text, `msg="ai run not stored"`) != 1 || !strings.Contains(text, "kind=broken") || !strings.Contains(text, "level=WARN") {
		t.Fatalf("log = %q", text)
	}
}
