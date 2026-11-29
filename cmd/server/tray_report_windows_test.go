package servercmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/services/desktop"

	"github.com/spf13/cobra"
)

// recordDialogs records the dialogs of the test instead of showing them.
func recordDialogs(t *testing.T) *[]string {
	t.Helper()
	dialogs := &[]string{}
	previous := showDialog
	showDialog = func(_, message string, _ bool) { *dialogs = append(*dialogs, message) }
	t.Cleanup(func() { showDialog = previous })
	return dialogs
}

// trayCommand is a command line that asked for the tray mode.
func trayCommand(t *testing.T) *cobra.Command {
	t.Helper()
	command := &cobra.Command{}
	command.Flags().Bool(trayFlagName, false, "")
	if err := command.Flags().Set(trayFlagName, "true"); err != nil {
		t.Fatal(err)
	}
	return command
}

// Feature: Double-click starts the tray build
//
//	Scenario: 開 log 之前的失敗跳一次錯誤視窗（go-desktop-shell: Early failure is visible）
//	  Given 系統匣啟動；一次找不到執行檔所在資料夾，一次 log 資料夾建不起來
//	  When 執行啟動指令，再把回傳的錯誤交給 ReportExit
//	  Then 指令回傳錯誤；錯誤視窗只跳一次，內容是原因
//
// spectra-scenario: go-desktop-shell / Early failure is visible
func Test_Run_FailureBeforeTheLogIsOpen_ShowsTheReasonOnce(t *testing.T) {
	notADirectory := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notADirectory, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name      string
		arguments []string
		host      hostEnvironment
		reason    string
	}{
		{
			name:   "the startup cannot be resolved",
			host:   hostEnvironment{executable: func() (string, error) { return "", errors.New("no executable path") }},
			reason: "no executable path",
		},
		{name: "the log cannot be opened", arguments: []string{filepath.Join(notADirectory, "startup.db")}, host: systemHost(), reason: "logs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			captureLog(t)
			dialogs := recordDialogs(t)
			previous := startupHost
			startupHost = func() hostEnvironment { return test.host }
			t.Cleanup(func() { startupHost = previous })

			err := Run(trayCommand(t), test.arguments)
			ReportExit([]string{"--tray"}, err)

			if err == nil || len(*dialogs) != 1 || !strings.Contains((*dialogs)[0], test.reason) {
				t.Fatalf("err %v, dialogs %q", err, *dialogs)
			}
		})
	}
}

// Feature: Double-click starts the tray build
//
//	Scenario: 系統匣啟動以錯誤結束而操作者還沒看到時跳錯誤視窗（go-desktop-shell: Early failure is visible）
//	  Given 命令列解析錯誤、系統匣介面的錯誤、伺服器自己結束的錯誤（已經跳過視窗）
//	  When 把結束的錯誤交給 ReportExit
//	  Then 系統匣啟動且尚未顯示的錯誤跳一次視窗；已顯示的、前景啟動的、沒有錯誤的都不跳
//
// spectra-scenario: go-desktop-shell / Early failure is visible
func Test_ReportExit_Table(t *testing.T) {
	rejected := errors.New("unknown flag: --no-such-flag")
	ended := &tray{}
	cause := errors.New("the server broke")
	ended.cause.Store(&cause)
	ended.lifecycle = finishedLifecycle(t, cause)
	quiet := &tray{lifecycle: finishedLifecycle(t, nil)}
	for _, test := range []struct {
		name         string
		arguments    []string
		buildDefault string
		err          error
		want         int
	}{
		{name: "rejected command line of the tray build", arguments: []string{"--no-such-flag"}, buildDefault: "true", err: rejected, want: 1},
		{name: "rejected command line asking for the tray", arguments: []string{"--tray", "--no-such-flag"}, err: rejected, want: 1},
		{name: "the shell failed", buildDefault: "true", err: quiet.finish(errors.New("the shell broke")), want: 1},
		{name: "the server failure was already shown", buildDefault: "true", err: ended.finish(nil)},
		{name: "foreground build", arguments: []string{"--no-such-flag"}, err: rejected},
		{name: "tray build asked for the foreground", arguments: []string{"--tray=false"}, buildDefault: "true", err: rejected},
		{name: "no error", buildDefault: "true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			captureLog(t)
			dialogs := recordDialogs(t)
			previous := defaultTray
			defaultTray = test.buildDefault
			t.Cleanup(func() { defaultTray = previous })

			ReportExit(test.arguments, test.err)

			if len(*dialogs) != test.want {
				t.Fatalf("dialogs %q, want %d (error %v)", *dialogs, test.want, test.err)
			}
		})
	}
}

// finishedLifecycle is a server that has already ended with err.
func finishedLifecycle(t *testing.T, err error) *desktop.Lifecycle {
	t.Helper()
	lifecycle := desktop.StartLifecycle(t.Context(), func(context.Context) error { return err })
	<-lifecycle.Done()
	return lifecycle
}
