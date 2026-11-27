package codex_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// Feature: codex 握手
//
//	Scenario: 只跑一次版本查詢，不開回合（setup-wizard-brain-step: Brain handshake API）
//	  Given 正常結束的假 codex
//	  When 做握手
//	  Then 成功；假 codex 只被啟動一次，參數只有 --version
func Test_Backend_Handshake_AsksTheVersionOnly(t *testing.T) {
	harness := newHarness(t, nil)

	err := harness.backend.Handshake(t.Context(), t.TempDir())

	calls := harness.calls()
	if err != nil || len(calls) != 1 || !slices.Equal(calls[0].Args, []string{"--version"}) {
		t.Fatalf("Handshake = %v, calls %+v", err, calls)
	}
}

// Feature: codex 握手
//
//	Scenario: 版本查詢失敗時回報結束狀態與 stderr（setup-wizard-brain-step: Brain handshake API）
//	  Given 寫一行 stderr 後以 1 結束的假 codex
//	  When 做握手
//	  Then 錯誤訊息含 stderr 那一行
func Test_Backend_Handshake_ReportsAFailedVersionQuery(t *testing.T) {
	harness := newHarness(t, map[int]string{1: "#stderr config file is broken\n#exit 1\n"})

	err := harness.backend.Handshake(t.Context(), t.TempDir())

	if err == nil || !strings.Contains(err.Error(), "config file is broken") {
		t.Fatalf("Handshake = %v", err)
	}
}

// Feature: codex 握手
//
//	Scenario: 呼叫端的時限到時結束 codex 與它的子行程（setup-wizard-brain-step: Handshake times out）
//	  Given 啟動子行程後不離開的假 codex
//	  When 以 2 秒時限做握手
//	  Then 回傳逾時錯誤；codex 與子行程都已不在執行
func Test_Backend_Handshake_DeadlineEndsTheTree(t *testing.T) {
	harness := newHarness(t, map[int]string{1: "#child\n#sleep\n"})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	err := harness.backend.Handshake(ctx, t.TempDir())

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Handshake = %v, want a deadline error", err)
	}
	codexPID, childPID := readProcessIDs(t, harness.pids)
	waitGone(t, codexPID, childPID)
}
