package mcpgateway_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"telebrain/services/mcpgateway"
)

// Feature: 外部 MCP 入口的紀錄清理
//
//	Scenario: 呼叫紀錄留 90 天、冪等紀錄留 30 天（external-mcp-gateway: Calls are audited and old records purged）
//	  Given 91 天與 89 天前的呼叫紀錄、31 天與 29 天前的冪等紀錄
//	  When 清理
//	  Then 只剩 89 天的呼叫與 29 天的冪等紀錄
//
// spectra-scenario: external-mcp-gateway / Old records are purged
func Test_Purge_DropsRecordsPastTheirRetention(t *testing.T) {
	f := newFixture(t)
	f.client(t, "claude")
	ctx := context.Background()
	at := func(days int) string { return f.now.AddDate(0, 0, -days).Format("2006-01-02 15:04:05-07:00") }
	for _, days := range []int{91, 89} {
		if err := f.db.WithContext(ctx).Exec(`INSERT INTO mcp_client_calls (client_id, tool_name, outcome, duration_ms, called_at) VALUES (1, 'x', 'ok', ?, ?)`, days, at(days)).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, days := range []int{31, 29} {
		if err := f.db.WithContext(ctx).Exec(`INSERT INTO mcp_client_idempotency (client_id, idempotency_key, request_sha256, todo_id, created_at) VALUES (1, ?, 'h', ?, ?)`, at(days), days, at(days)).Error; err != nil {
			t.Fatal(err)
		}
	}

	running, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		mcpgateway.KeepPurging(running, f.clients, func() time.Time { return f.now }, time.Hour)
	}()
	var calls, keys []int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		calls, keys = nil, nil
		f.db.WithContext(ctx).Raw(`SELECT duration_ms FROM mcp_client_calls`).Scan(&calls)
		f.db.WithContext(ctx).Raw(`SELECT todo_id FROM mcp_client_idempotency`).Scan(&keys)
		if len(calls) == 1 && len(keys) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	<-done

	if !slices.Equal(calls, []int{89}) || !slices.Equal(keys, []int{29}) {
		t.Fatalf("calls %v, keys %v", calls, keys)
	}
}
