package servercmd

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/environment"
	"telebrain/services/desktop"
	"telebrain/services/supervisor"

	"pkg/rdbms"
)

// windowState is the page a window shows, whether it is visible and how often it was maximized.
type windowState struct {
	url       string
	visible   bool
	maximized int
}

// shownWindow records the state of the tray window.
type shownWindow struct {
	mutex   sync.Mutex
	current windowState
}

func (window *shownWindow) Show()  { window.set(func() { window.current.visible = true }) }
func (window *shownWindow) Hide()  { window.set(func() { window.current.visible = false }) }
func (window *shownWindow) Focus() {}
func (window *shownWindow) Navigate(url string) {
	window.set(func() { window.current.url = url })
}
func (window *shownWindow) Maximize()       { window.set(func() { window.current.maximized++ }) }
func (window *shownWindow) IsVisible() bool { return window.state().visible }

func (window *shownWindow) set(change func()) {
	window.mutex.Lock()
	defer window.mutex.Unlock()
	change()
}

func (window *shownWindow) state() windowState {
	window.mutex.Lock()
	defer window.mutex.Unlock()
	return window.current
}

// startWithWindow starts a tray on the database whose window is recorded; running is closed once the shell runs.
func startWithWindow(t *testing.T, dbPath string, running <-chan struct{}) (*recordedTray, *shownWindow, *supervisor.State) {
	t.Helper()
	app, cleanup, err := assemble(t.Context(), environment.Options{DBPath: dbPath})
	if err != nil {
		t.Fatal(err)
	}
	window := &shownWindow{}
	recorded := &recordedTray{tray: &tray{report: func(string) {}, quit: func() {}}}
	recorded.console = newConsole(desktop.NewManager(func(url string) desktop.Window {
		window.set(func() { window.current.url = url })
		return window
	}), app.State())
	recorded.openWindowOnStart(t.Context(), app.State(), running)
	recorded.start(t.Context(), app, cleanup)
	t.Cleanup(func() { _ = recorded.shutdown() })
	return recorded, window, app.State()
}

func waitShown(t *testing.T, window *shownWindow) windowState {
	t.Helper()
	for deadline := time.Now().Add(startupWait); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if state := window.state(); state.visible && state.maximized > 0 {
			return state
		}
	}
	t.Fatalf("the window was never shown: %+v", window.state())
	return windowState{}
}

// emptyDatabase is a migrated database without settings, so the server starts in setup mode.
func emptyDatabase(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "empty.db")
	db, err := rdbms.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rdbms.Close(db) }()
	if err := migrate.Run(ctx, db, discard{}); err != nil {
		t.Fatal(err)
	}
	return path
}

type discard struct{}

func (discard) Write(data []byte) (int, error) { return len(data), nil }

// Feature: 啟動後打開視窗
//
//	Scenario: 系統匣啟動完成後開出最大化的控制台視窗（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 已存設定、Telegram 可用的系統匣伺服器；介面還沒開始執行
//	  When 伺服器啟動完成之後介面開始執行
//	  Then 介面執行前視窗不動；之後開出 status 頁並最大化
//
// spectra-scenario: go-desktop-shell / Double-click opens the window
// spectra-scenario: go-desktop-shell / Login auto-start opens the window
func Test_Tray_OpensTheMaximizedWindowOnceStarted(t *testing.T) {
	startBot(t, &heldBot{})
	captureLog(t)
	running := make(chan struct{})
	_, window, state := startWithWindow(t, storedSettingsDatabase(t), running)
	for deadline := time.Now().Add(startupWait); !state.Snapshot().StartupComplete && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	before := window.state()

	close(running)

	shown := waitShown(t, window)
	if before.visible || before.url != "" || !strings.HasSuffix(shown.url, "/?view=status") {
		t.Fatalf("before the shell ran %+v, shown %+v", before, shown)
	}
}

// Feature: 啟動後打開視窗
//
//	Scenario: 設定模式啟動時開出最大化的設定頁（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 沒有設定的系統匣伺服器
//	  When 啟動
//	  Then 視窗開出 ?view=settings 並最大化
//
// spectra-scenario: go-desktop-shell / Double-click opens the window
func Test_Tray_OpensTheMaximizedSetupPageOnFirstRun(t *testing.T) {
	captureLog(t)
	running := make(chan struct{})
	close(running)

	_, window, _ := startWithWindow(t, emptyDatabase(t), running)

	if shown := waitShown(t, window); !strings.HasSuffix(shown.url, "/?view=settings") {
		t.Fatalf("shown %+v", shown)
	}
}

// Feature: 重開視窗保留目前的頁面
//
//	Scenario: 設定模式中從系統匣或第二次啟動叫回視窗，不離開設定頁（go-desktop-shell: Reopening the window keeps the current page）
//	  Given 沒有設定的系統匣伺服器開出的設定頁視窗被收起
//	  When 以系統匣選單與第二次啟動共用的路徑重開
//	  Then 視窗重新顯示、最大化，網址仍是同一個設定頁
//
// spectra-scenario: go-desktop-shell / Second launch during the wizard
func Test_Tray_ReopenKeepsTheSetupPage(t *testing.T) {
	captureLog(t)
	running := make(chan struct{})
	close(running)
	recorded, window, _ := startWithWindow(t, emptyDatabase(t), running)
	before := waitShown(t, window)
	window.Hide()

	recorded.openWindow()

	after := window.state()
	if !after.visible || after.url != before.url || after.maximized <= before.maximized {
		t.Fatalf("before %+v, after %+v", before, after)
	}
}

// Feature: 啟動後打開視窗
//
//	Scenario: 介面一直沒開始執行時結束伺服器不會卡住（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 等著介面開始執行才能開窗的伺服器
//	  When 結束
//	  Then 在時限內正常結束
func Test_Tray_ExitWhileTheShellNeverRuns(t *testing.T) {
	captureLog(t)
	recorded, window, _ := startWithWindow(t, emptyDatabase(t), make(chan struct{}))
	time.Sleep(300 * time.Millisecond)

	started := time.Now()
	err := recorded.shutdown()

	if err != nil || time.Since(started) > 10*time.Second || window.state().visible {
		t.Fatalf("err %v after %s, window %+v", err, time.Since(started), window.state())
	}
}
