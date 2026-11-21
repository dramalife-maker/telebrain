//go:build windows

package desktop_test

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"telebrain/services/desktop"
)

// Environment variables that turn the test binary into a second process of the single-instance tests.
const (
	roleEnv    = "TELEBRAIN_TEST_INSTANCE_ROLE"
	nameEnv    = "TELEBRAIN_TEST_INSTANCE_NAME"
	roleHold   = "hold"
	roleLaunch = "launch"
)

func TestMain(m *testing.M) {
	switch os.Getenv(roleEnv) {
	case roleHold:
		holdInstance()
	case roleLaunch:
		launchInstance()
	}
	os.Exit(m.Run())
}

// holdInstance takes the single-instance lock, reports it on standard output and keeps it until the process is killed.
func holdInstance() {
	instance, err := desktop.AcquireSingleInstance(os.Getenv(nameEnv))
	if err != nil {
		fmt.Println("refused")
		os.Exit(3)
	}
	defer instance.Release()
	fmt.Println("held")
	time.Sleep(time.Hour)
	os.Exit(0)
}

// launchInstance is a second launch: it must find the lock held and exit with zero.
func launchInstance() {
	if _, err := desktop.AcquireSingleInstance(os.Getenv(nameEnv)); !errors.Is(err, desktop.ErrAlreadyRunning) {
		fmt.Println("unexpected:", err)
		os.Exit(3)
	}
	os.Exit(0)
}

func uniqueName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("Local\\telebrain-test-%d-%d", os.Getpid(), time.Now().UnixNano())
}

func startRole(t *testing.T, role, name string) *exec.Cmd {
	t.Helper()
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), roleEnv+"="+role, nameEnv+"="+name)
	return command
}

// Feature: 單一實例
//
//	Scenario: 第二次啟動通知第一個實例顯示視窗後結束（go-desktop-shell: Single instance brings back the window）
//	  Given 第一個實例持有鎖
//	  When 另一個行程再啟動
//	  Then 第二個行程取不到鎖、以 0 結束；第一個實例收到顯示視窗的通知
func Test_SingleInstance_SecondLaunchNotifiesTheFirst(t *testing.T) {
	name := uniqueName(t)
	first, err := desktop.AcquireSingleInstance(name)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Release()

	output, launchErr := startRole(t, roleLaunch, name).CombinedOutput()

	if launchErr != nil {
		t.Fatalf("the second launch failed: %v\n%s", launchErr, output)
	}
	select {
	case <-first.Shown():
	case <-time.After(5 * time.Second):
		t.Fatal("the first instance was not told to show its window")
	}
}

// Feature: 單一實例
//
//	Scenario: 強制結束後可重新取得（go-desktop-shell: Single instance brings back the window）
//	  Given 另一個行程持有鎖
//	  When 先嘗試取得、再強制結束該行程後重試
//	  Then 持有期間取得失敗並回 ErrAlreadyRunning；結束後可以取得
func Test_SingleInstance_AfterAForcedKillTheLockCanBeTakenAgain(t *testing.T) {
	name := uniqueName(t)
	holder := startRole(t, roleHold, name)
	stdout, err := holder.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Process.Kill(); _ = holder.Wait() }()
	if line, _ := bufio.NewReader(stdout).ReadString('\n'); line != "held\r\n" && line != "held\n" {
		t.Fatalf("the holder said %q", line)
	}

	_, whileHeld := desktop.AcquireSingleInstance(name)
	if err := holder.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = holder.Wait()
	var after *desktop.SingleInstance
	var afterErr error
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if after, afterErr = desktop.AcquireSingleInstance(name); afterErr == nil {
			break
		}
	}

	if !errors.Is(whileHeld, desktop.ErrAlreadyRunning) {
		t.Fatalf("while held: %v", whileHeld)
	}
	if afterErr != nil {
		t.Fatalf("after the kill: %v", afterErr)
	}
	after.Release()
}
