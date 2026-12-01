package desktop_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"telebrain/services/desktop"
)

// Feature: 視窗要開哪一頁
//
//	Scenario: 進入 setup 模式時開啟並聚焦設定頁，不跳對話框也不結束（go-desktop-shell: Tray-mode logs and failures）
//	  Given 還沒開過視窗
//	  When 服務通知進入 setup 模式，設定頁網址帶 ?view=settings
//	  Then 視窗以該網址建立、顯示並聚焦
func Test_Console_SetupEntered_OpensTheSettingsPage(t *testing.T) {
	factory := &windowFactory{}
	base := "http://127.0.0.1:5555"
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base }, func() bool { return false })
	settingsURL := base + "/?view=settings"

	console.SetupEntered(settingsURL)
	window := factory.created[0]
	afterSetup := [3]any{window.startedURL, window.visible, window.focuses}

	if afterSetup != [3]any{settingsURL, true, 1} || len(factory.created) != 1 {
		t.Fatalf("window after setup = %v, windows %d", afterSetup, len(factory.created))
	}
}

// Feature: 重開視窗保留目前的頁面
//
//	Scenario: 視窗裡已經有頁面時，重開只顯示並拉到最前面（go-desktop-shell: Reopening the window keeps the current page）
//	  Given 精靈進行中的設定頁視窗被收到系統匣
//	  When 服務換到執行模式與另一個網址後重開視窗，再重開一次
//	  Then 沒有建立第二個視窗，也沒有導向或重新載入
//
// spectra-scenario: go-desktop-shell / Reopen from the tray during the wizard
// spectra-scenario: go-desktop-shell / Second launch during the wizard
func Test_Console_Reopen_KeepsThePageTheWindowHolds(t *testing.T) {
	factory := &windowFactory{}
	base, setup := "http://127.0.0.1:5555", true
	manager := desktop.NewManager(factory.create)
	console := desktop.NewConsole(manager, func() string { return base }, func() bool { return setup })
	console.SetupEntered(base + "/?view=settings")
	manager.Hide()
	base, setup = "http://127.0.0.1:8765", false

	first := console.Reopen()
	second := console.Reopen()

	window := factory.created[0]
	if first != nil || second != nil || len(factory.created) != 1 || len(window.navigated) != 0 || !window.visible {
		t.Fatalf("errors %v %v, windows %d, navigated %v, visible %v", first, second, len(factory.created), window.navigated, window.visible)
	}
}

// Feature: 重開視窗保留目前的頁面
//
//	Scenario: 視窗還沒載入過頁面時，依目前模式載入（go-desktop-shell: Reopening the window keeps the current page）
//	  Given 還沒開過視窗，服務分別在設定模式與執行模式
//	  When 重開視窗
//	  Then 設定模式開設定頁，執行模式開 status 頁
func Test_Console_Reopen_LoadsThePageOfTheMode(t *testing.T) {
	tests := []struct {
		name  string
		setup bool
		want  string
	}{
		{name: "setup mode", setup: true, want: "http://127.0.0.1:5555/?view=settings"},
		{name: "running mode", want: "http://127.0.0.1:5555/?view=status"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			factory := &windowFactory{}
			console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return "http://127.0.0.1:5555" }, func() bool { return testCase.setup })

			err := console.Reopen()

			if err != nil || len(factory.created) != 1 || factory.created[0].startedURL != testCase.want || !factory.created[0].visible {
				t.Fatalf("err %v, windows %+v", err, factory.created)
			}
		})
	}
}

// Feature: 重開視窗保留目前的頁面
//
//	Scenario: 保留頁面的重開仍以最大化顯示（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 開過的視窗
//	  When 收起後重開，顯示中再重開
//	  Then 每次都在顯示之後、聚焦之前最大化
//
// spectra-scenario: go-desktop-shell / Reopen from tray
func Test_Console_Reopen_ShowsTheWindowMaximized(t *testing.T) {
	factory := &windowFactory{}
	manager := desktop.NewManager(factory.create)
	console := desktop.NewConsole(manager, func() string { return "http://127.0.0.1:8765" }, func() bool { return false })
	console.SetupEntered("http://127.0.0.1:5555/?view=settings")
	window := factory.created[0]
	manager.Hide()
	var seen []string
	for range 2 {
		before := len(window.calls)
		if err := console.Reopen(); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, strings.Join(window.calls[before:], ","))
	}

	if want := []string{"show,maximize,focus", "maximize,focus"}; !slices.Equal(seen, want) {
		t.Fatalf("calls per reopen = %q, want %q", seen, want)
	}
}

// Feature: 視窗要開哪一頁
//
//	Scenario: 服務還沒就緒時開視窗回錯誤，不建立視窗（go-desktop-shell: Tray menu and window）
//	  Given 服務尚未回報任何網址
//	  When 從系統匣開啟視窗
//	  Then 回傳 ErrNotReady，沒有建立視窗
func Test_Console_Reopen_BeforeTheServiceIsReady(t *testing.T) {
	factory := &windowFactory{}
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return "" }, func() bool { return false })

	err := console.Reopen()

	if !errors.Is(err, desktop.ErrNotReady) || len(factory.created) != 0 {
		t.Fatalf("err %v, windows %d", err, len(factory.created))
	}
}

// Feature: 用瀏覽器開啟
//
//	Scenario: 瀏覽器入口開啟服務目前的網址，不論 running 或 setup 的實際 port（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given 服務回報目前網址 http://127.0.0.1:49152（setup 模式的 OS 指定 port）後又改成 http://127.0.0.1:8765
//	  When 各選一次瀏覽器入口
//	  Then 啟動函式依序拿到 <當時網址>/?view=status，不建立視窗
func Test_Console_OpenBrowser_UsesTheCurrentAddress(t *testing.T) {
	factory := &windowFactory{}
	base := "http://127.0.0.1:49152"
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base }, func() bool { return false })
	var opened []string
	launch := func(url string) error { opened = append(opened, url); return nil }

	firstErr := console.OpenBrowser(launch)
	base = "http://127.0.0.1:8765"
	secondErr := console.OpenBrowser(launch)

	if firstErr != nil || secondErr != nil || len(opened) != 2 || opened[0] != "http://127.0.0.1:49152/?view=status" || opened[1] != "http://127.0.0.1:8765/?view=status" || len(factory.created) != 0 {
		t.Fatalf("errors %v %v, opened %v, windows %d", firstErr, secondErr, opened, len(factory.created))
	}
}

// Feature: 用瀏覽器開啟
//
//	Scenario: 網址還沒就緒或瀏覽器啟動失敗時回錯誤，不啟動或帶出原因（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given 服務尚未回報網址；另一個啟動函式會失敗
//	  When 選瀏覽器入口
//	  Then 前者回 ErrNotReady 且沒有啟動瀏覽器；後者的錯誤帶「無法開啟瀏覽器」與原因
func Test_Console_OpenBrowser_Failures(t *testing.T) {
	notReady := desktop.NewConsole(desktop.NewManager((&windowFactory{}).create), func() string { return "" }, func() bool { return false })
	launched := false
	notReadyErr := notReady.OpenBrowser(func(string) error { launched = true; return nil })

	ready := desktop.NewConsole(desktop.NewManager((&windowFactory{}).create), func() string { return "http://127.0.0.1:8765" }, func() bool { return false })
	failure := errors.New("找不到瀏覽器")
	failedErr := ready.OpenBrowser(func(string) error { return failure })

	if !errors.Is(notReadyErr, desktop.ErrNotReady) || launched {
		t.Fatalf("not ready: err %v, launched %v", notReadyErr, launched)
	}
	if failedErr == nil || !errors.Is(failedErr, failure) || !strings.Contains(failedErr.Error(), "無法開啟瀏覽器") || !strings.Contains(failedErr.Error(), "找不到瀏覽器") {
		t.Fatalf("failed: err %v", failedErr)
	}
}

// Feature: 啟動後打開視窗
//
//	Scenario: 服務第一次啟動完成時開 status 頁；之後的重啟不動視窗（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 還沒開過視窗的執行模式服務
//	  When 啟動完成，套用設定換了 port 之後又啟動完成
//	  Then 第一次開出最大化的 status 頁；第二次視窗沒有任何動作
//
// spectra-scenario: go-desktop-shell / Double-click opens the window
// spectra-scenario: go-desktop-shell / Login auto-start opens the window
func Test_Console_StartupCompleted_OpensTheStatusPageOnce(t *testing.T) {
	factory := &windowFactory{}
	base := "http://127.0.0.1:8765"
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base }, func() bool { return false })

	first := console.StartupCompleted()
	window := factory.created[0]
	calls := append([]string(nil), window.calls...)
	base = "http://127.0.0.1:8766"
	second := console.StartupCompleted()

	if first != nil || second != nil || window.startedURL != "http://127.0.0.1:8765/?view=status" || !slices.Equal(calls, []string{"show", "maximize", "focus"}) {
		t.Fatalf("errors %v %v, started at %q, calls %q", first, second, window.startedURL, calls)
	}
	if len(factory.created) != 1 || len(window.navigated) != 0 || len(window.calls) != len(calls) {
		t.Fatalf("a later start touched the window: navigated %v, calls %q", window.navigated, window.calls)
	}
}

// Feature: 啟動後打開視窗
//
//	Scenario: 先進設定模式時由設定頁開窗，之後啟動完成不把視窗導走（go-desktop-shell: Tray mode opens a maximized window on start）
//	  Given 進入設定模式而開出的視窗
//	  When 精靈套用設定後啟動完成
//	  Then 視窗仍在設定頁網址，沒有導向
func Test_Console_StartupCompleted_AfterSetupLeavesTheWizard(t *testing.T) {
	factory := &windowFactory{}
	base := "http://127.0.0.1:5555"
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base }, func() bool { return false })
	console.SetupEntered(base + "/?view=settings")
	window := factory.created[0]
	calls := len(window.calls)
	base = "http://127.0.0.1:8765"

	err := console.StartupCompleted()

	if err != nil || len(window.navigated) != 0 || len(window.calls) != calls {
		t.Fatalf("err %v, navigated %v, calls %q", err, window.navigated, window.calls)
	}
}
