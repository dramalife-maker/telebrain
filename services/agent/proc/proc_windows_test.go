//go:build windows

package proc_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"testing"
	"time"

	"telebrain/services/agent/proc"
)

const (
	roleEnv    = "TELEBRAIN_TEST_PROC_ROLE"
	roleParent = "parent"
	roleSleep  = "sleep"
)

func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case roleSleep:
		signal.Ignore()
		time.Sleep(time.Hour)
		return
	case roleParent:
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), roleEnv+"="+roleSleep)
		if err := child.Start(); err != nil {
			os.Exit(3)
		}
		fmt.Println(child.Process.Pid)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func processAlive(pid int) bool {
	output, err := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV").Output()
	return err == nil && strings.Contains(string(output), fmt.Sprintf(`"%d"`, pid))
}

// Feature: agent 行程終止
//
//	Scenario: agent 先結束後，留下的子行程仍會被結束（go-desktop-shell: Graceful shutdown from tray）
//	  Given 啟動後立刻結束、但留下一個睡眠子行程的行程，已登記為一棵行程樹
//	  When 它結束之後呼叫 TerminateTree
//	  Then 子行程在呼叫前還活著、呼叫後已結束
func Test_TerminateTree_EndsChildrenThatOutliveTheirParent(t *testing.T) {
	parent := exec.Command(os.Args[0])
	parent.Env = append(os.Environ(), roleEnv+"="+roleParent)
	proc.Configure(parent)
	stdout, err := parent.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := parent.Start(); err != nil {
		t.Fatal(err)
	}
	proc.Started(parent)
	line, _ := bufio.NewReader(stdout).ReadString('\n')
	var childPID int
	if _, err := fmt.Sscanf(line, "%d", &childPID); err != nil {
		t.Fatalf("parent said %q", line)
	}
	_, _ = parent.Process.Wait()
	t.Cleanup(func() {
		if process, err := os.FindProcess(childPID); err == nil {
			_ = process.Kill()
		}
	})
	if !processAlive(childPID) {
		t.Fatal("the child did not outlive its parent")
	}

	proc.TerminateTree(parent)

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && processAlive(childPID); time.Sleep(50 * time.Millisecond) {
	}
	if processAlive(childPID) {
		t.Fatal("the orphaned child is still running")
	}
}
