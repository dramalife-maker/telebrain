package acp_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"telebrain/services/agent/acp"
)

// assertOnlyInitialized fails unless the fake agent received initialize and no other request.
func assertOnlyInitialized(t *testing.T, capturePath string) {
	t.Helper()
	capture := readCapture(t, capturePath)
	var methods []string
	for _, line := range strings.Split(strings.TrimSpace(capture), "\n") {
		if method, _, _ := strings.Cut(line, " "); method != "argv" {
			methods = append(methods, method)
		}
	}
	if len(methods) != 1 || methods[0] != "initialize" {
		t.Fatalf("the agent received %v, want initialize only", methods)
	}
}

// Feature: ACP 握手
//
//	Scenario: 只做 initialize 就結束整棵行程樹，不認證、不開 session、不送 prompt（setup-wizard-brain-step: Brain handshake API）
//	  Given 會啟動子行程的假 agent
//	  When 做握手
//	  Then 成功；假 agent 只收到 initialize；啟動參數是 session 啟動時的參數；agent 與子行程都已不在執行
func Test_Backend_Handshake_InitializesOnlyAndEndsTheTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(fakePIDFileEnv, pidFile)
	backend, capturePath := newBackend(t, modeNormal)

	err := backend.Handshake(t.Context(), t.TempDir())

	if err != nil {
		t.Fatalf("Handshake = %v", err)
	}
	assertOnlyInitialized(t, capturePath)
	if capture := readCapture(t, capturePath); !strings.Contains(capture, "argv --allowedTools mcp__* --permission-mode acceptEdits") {
		t.Fatalf("spawn arguments: %s", capture)
	}
	agentPID, childPID := readProcessIDs(t, pidFile)
	waitGone(t, agentPID, childPID)
}

// Feature: ACP 握手
//
//	Scenario: 初始化失敗時回報 agent 的錯誤與它寫到 stderr 的內容，行程樹結束（setup-wizard-brain-step: Brain handshake API）
//	  Given initialize 回錯誤並在 stderr 寫一行的假 agent
//	  When 做握手
//	  Then 錯誤訊息含 agent 的錯誤與 stderr 那一行；agent 與子行程都已不在執行
func Test_Backend_Handshake_InitializationError(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(fakePIDFileEnv, pidFile)
	backend, capturePath := newBackend(t, modeInitError)

	err := backend.Handshake(t.Context(), t.TempDir())

	if err == nil || !strings.Contains(err.Error(), "not authenticated") || !strings.Contains(err.Error(), "please sign in first") {
		t.Fatalf("Handshake = %v", err)
	}
	assertOnlyInitialized(t, capturePath)
	agentPID, childPID := readProcessIDs(t, pidFile)
	waitGone(t, agentPID, childPID)
}

// Feature: ACP 握手
//
//	Scenario: 呼叫端的時限到時握手失敗，agent 與子行程都被結束（setup-wizard-brain-step: Handshake times out）
//	  Given 不回應 initialize、且啟動了子行程的假 agent
//	  When 以 2 秒時限做握手
//	  Then 回傳逾時錯誤；agent 與子行程都已不在執行；假 agent 沒有收到其他請求
func Test_Backend_Handshake_DeadlineEndsTheTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(fakePIDFileEnv, pidFile)
	backend, capturePath := newBackend(t, modeSilentInit)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	err := backend.Handshake(ctx, t.TempDir())

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Handshake = %v, want a deadline error", err)
	}
	agentPID, childPID := readProcessIDs(t, pidFile)
	waitGone(t, agentPID, childPID)
	assertOnlyInitialized(t, capturePath)
}

// Feature: ACP 握手
//
//	Scenario: 指令不存在時握手回錯誤（setup-wizard-brain-step: Command missing）
//	  Given 不存在的指令
//	  When 做握手
//	  Then 回傳點名該指令的錯誤
func Test_Backend_Handshake_MissingCommand(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-agent")
	backend := acp.NewBackend(missing, nil, acp.ClaudeCodeProfile{})

	err := backend.Handshake(t.Context(), os.TempDir())

	if err == nil || !strings.Contains(err.Error(), "no-such-agent") {
		t.Fatalf("Handshake = %v", err)
	}
}
