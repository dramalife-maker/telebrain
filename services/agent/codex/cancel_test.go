package codex_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
)

type denyAllGate struct{ asks int }

func (gate *denyAllGate) Allow(context.Context, domain.PermissionAsk) bool {
	gate.asks++
	return false
}

// readProcessIDs waits for the fake codex to write "<codex pid> <child pid>".
func readProcessIDs(t *testing.T, path string) (codexPID, childPID int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		content, err := os.ReadFile(path)
		if err == nil {
			if count, _ := fmt.Sscanf(string(content), "%d %d", &codexPID, &childPID); count == 2 {
				return codexPID, childPID
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the fake codex did not report its process ids")
	return 0, 0
}

func waitGone(t *testing.T, pids ...int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		running := false
		for _, pid := range pids {
			running = running || processAlive(pid)
		}
		if !running {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("processes %v are still running", pids)
}

// stuckTurn is a turn that reports its thread, starts a child process and then waits forever.
const stuckTurn = `{"type":"thread.started","thread_id":"T1"}
#child
#sleep
`

// Feature: codex 的權限
//
//	Scenario: 權限閘門從未被諮詢，每條命令列都帶 bypass 旗標（go-codex-headless: Codex runs without permission gating）
//	  Given 拒絕一切的權限閘門與 auto 模式的 session
//	  When 跑兩個回合（第二個續接）
//	  Then 閘門沒被呼叫，兩條命令列都有 --dangerously-bypass-approvals-and-sandbox
func Test_Prompt_NeverConsultsGate_AlwaysBypasses(t *testing.T) {
	h := newHarness(t, nil)
	gate := &denyAllGate{}
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir(), Mode: domain.ModeAuto, Gate: gate})

	_, firstErr := session.Prompt(t.Context(), "one")
	_, secondErr := session.Prompt(t.Context(), "two")

	calls := h.calls()
	if firstErr != nil || secondErr != nil || gate.asks != 0 || len(calls) != 2 {
		t.Fatalf("errors %v %v, gate asks %d, calls %d", firstErr, secondErr, gate.asks, len(calls))
	}
	for _, call := range calls {
		if !strings.Contains(strings.Join(call.Args, " "), "--dangerously-bypass-approvals-and-sandbox") {
			t.Fatalf("args = %q", call.Args)
		}
	}
}

// Feature: codex 的取消
//
//	Scenario: 取消進行中的回合結束整棵行程樹並保留 thread id（go-codex-headless: Cancelling a codex turn ends the process tree and keeps the thread）
//	  Given 已回報 thread T1、啟動子行程後卡住的假 codex
//	  When 取消 prompt 的 context
//	  Then codex 與它的子行程都已結束，prompt 回 context 的取消錯誤，session id 仍是 T1
func Test_Prompt_ContextCancel_EndsProcessTree_KeepsThread(t *testing.T) {
	h := newHarness(t, map[int]string{1: stuckTurn})
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := session.Prompt(ctx, "hi")
		result <- err
	}()
	codexPID, childPID := readProcessIDs(t, h.pids)

	cancel()

	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Prompt did not return after the cancel")
	}
	waitGone(t, codexPID, childPID)
	if session.ID() != "T1" {
		t.Fatalf("ID = %q", session.ID())
	}
}

// Feature: codex 的取消
//
//	Scenario: Cancel 方法結束回合且不算錯誤（go-codex-headless: Cancelling a codex turn ends the process tree and keeps the thread）
//	  Given 已回報 thread T1、卡住的假 codex
//	  When 呼叫 session.Cancel
//	  Then prompt 以停止原因 cancelled 返回且沒有錯誤，行程樹結束，session id 仍是 T1
func Test_Session_Cancel_EndsTurnAsCancelled(t *testing.T) {
	h := newHarness(t, map[int]string{1: stuckTurn})
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})
	type outcome struct {
		finished domain.Finished
		err      error
	}
	result := make(chan outcome, 1)
	go func() {
		finished, err := session.Prompt(t.Context(), "hi")
		result <- outcome{finished, err}
	}()
	codexPID, childPID := readProcessIDs(t, h.pids)

	cancelErr := session.Cancel(t.Context())

	select {
	case got := <-result:
		if cancelErr != nil || got.err != nil || got.finished.StopReason != "cancelled" {
			t.Fatalf("cancel err %v, outcome %+v", cancelErr, got)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("Prompt did not return after Cancel")
	}
	waitGone(t, codexPID, childPID)
	if session.ID() != "T1" {
		t.Fatalf("ID = %q", session.ID())
	}
}

// Feature: codex 的逾時
//
//	Scenario: 回合長時間沒有輸出時回逾時錯誤並結束行程樹（go-codex-headless: Cancelling a codex turn ends the process tree and keeps the thread）
//	  Given 卡住的假 codex 與 500 毫秒的靜默逾時
//	  When 送出 prompt
//	  Then 回傳 prompt 階段的 TimeoutError，codex 與子行程都已結束
func Test_Prompt_Silence_TimesOut(t *testing.T) {
	h := newHarness(t, map[int]string{1: stuckTurn}, codex.WithPromptTimeout(500*time.Millisecond))
	session, _ := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})

	_, err := session.Prompt(t.Context(), "hi")

	var timeout *domain.TimeoutError
	if !errors.As(err, &timeout) || timeout.Phase != domain.PhasePrompt {
		t.Fatalf("err = %v", err)
	}
	codexPID, childPID := readProcessIDs(t, h.pids)
	waitGone(t, codexPID, childPID)
}
