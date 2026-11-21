package acp_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// readProcessIDs waits for the fake agent to write "<agent pid> <child pid>" to pidFile.
func readProcessIDs(t *testing.T, pidFile string) (agentPID, childPID int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		content, err := os.ReadFile(pidFile)
		if err == nil {
			if count, _ := fmt.Sscanf(string(content), "%d %d", &agentPID, &childPID); count == 2 {
				return agentPID, childPID
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the fake agent did not report its process ids")
	return 0, 0
}

// waitGone waits until no process in pids is running.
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

// Feature: agent 行程終止
//
//	Scenario: 握手失敗時 agent 與它的子行程都被結束（go-agent-registry: Agent processes are started and terminated as a tree）
//	  Given 會啟動子行程、且初始化時不回應的假 agent
//	  When 開啟 session 因初始化逾時失敗
//	  Then agent 行程與子行程都已不在執行
func Test_Backend_HandshakeFailure_TerminatesProcessTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(fakePIDFileEnv, pidFile)
	backend, _ := newBackend(t, modeSilentInit, acp.WithTimeouts(2*time.Second, time.Minute))

	_, err := backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})

	agentPID, childPID := readProcessIDs(t, pidFile)
	if err == nil {
		t.Fatal("Open must fail when the agent never answers initialize")
	}
	waitGone(t, agentPID, childPID)
}

// Feature: agent 行程終止
//
//	Scenario: Close 的寬限逾時後結束整棵行程樹並返回（go-agent-registry: Agent processes are started and terminated as a tree）
//	  Given 會啟動子行程、且輸入關閉後仍不離開的假 agent，寬限時間很短
//	  When 開啟 session 後呼叫 Close
//	  Then Close 返回，agent 行程與子行程都已不在執行
func Test_Session_Close_AfterGrace_TerminatesProcessTree(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(fakePIDFileEnv, pidFile)
	backend, _ := newBackend(t, modeIgnoreClose, acp.WithCloseGrace(300*time.Millisecond))
	session, err := backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	agentPID, childPID := readProcessIDs(t, pidFile)

	closeErr := session.Close(t.Context())

	if closeErr != nil {
		t.Fatalf("Close = %v", closeErr)
	}
	waitGone(t, agentPID, childPID)
}
