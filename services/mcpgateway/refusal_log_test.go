package mcpgateway_test

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"
)

// captureLog collects the log lines written until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	captured, previous := &bytes.Buffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(captured, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return captured
}

// Feature: 外部 MCP 入口的拒絕紀錄
//
//	Scenario: 421、403 與 401 的 warn 紀錄合計每 60 秒最多 20 行，超過的併成一行摘要（external-mcp-gateway: Gateway checks path, host, token, rate and size）
//	  Given 沒有 token、Host 不符或帶 Origin 的請求
//	  When 60 秒內送 100 次，過了 61 秒再送一次
//	  Then 第一個視窗只有 20 行 warn；之後先寫一行略過 80 筆的摘要，再寫這次的拒絕
//
// spectra-scenario: external-mcp-gateway / Refusal logging is capped
func Test_Gateway_CapsTheLinesOfRefusedRequests(t *testing.T) {
	f := newFixture(t)
	captured := captureLog(t)
	warnings := func() []string {
		var lines []string
		for line := range strings.Lines(captured.String()) {
			if strings.Contains(line, "level=WARN") {
				lines = append(lines, line)
			}
		}
		return lines
	}

	for index := range 100 {
		switch index % 3 {
		case 0:
			f.status(t, "/mcp", allowedHost, "", initialize)
		case 1:
			f.status(t, "/mcp", "other.example", "", initialize)
		default:
			f.statusFrom(t, "https://example.com", "/mcp", allowedHost, "", initialize)
		}
	}
	first := len(warnings())
	f.now = f.now.Add(61 * time.Second)
	captured.Reset()
	status := f.status(t, "/mcp", allowedHost, "", initialize)

	later := warnings()
	if first != 20 || status != http.StatusUnauthorized || len(later) != 2 || !strings.Contains(later[0], "skipped=80") || !strings.Contains(later[1], "no valid token") {
		t.Fatalf("first window %d lines, later %q", first, later)
	}
}
