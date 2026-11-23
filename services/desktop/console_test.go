package desktop_test

import (
	"errors"
	"strings"
	"testing"

	"telebrain/services/desktop"
)

// Feature: 視窗要開哪一頁
//
//	Scenario: 進入 setup 模式時開啟並聚焦設定頁，不跳對話框也不結束（go-desktop-shell: Tray-mode logs and failures）
//	  Given 還沒開過視窗
//	  When 服務通知進入 setup 模式，設定頁網址帶 ?view=settings
//	  Then 視窗以該網址建立、顯示並聚焦；之後從系統匣開視窗時導向目前服務的 status 頁
func Test_Console_SetupEntered_OpensTheSettingsPage(t *testing.T) {
	factory := &windowFactory{}
	base := "http://127.0.0.1:5555"
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base })
	settingsURL := base + "/?view=settings"

	console.SetupEntered(settingsURL)
	window := factory.created[0]
	afterSetup := [3]any{window.startedURL, window.visible, window.focuses}
	err := console.OpenStatus()

	if afterSetup != [3]any{settingsURL, true, 1} {
		t.Fatalf("window after setup = %v", afterSetup)
	}
	if err != nil || len(factory.created) != 1 || len(window.navigated) != 1 || window.navigated[0] != base+"/?view=status" {
		t.Fatalf("err %v, windows %d, navigated %v", err, len(factory.created), window.navigated)
	}
}

// Feature: 視窗要開哪一頁
//
//	Scenario: 服務還沒就緒時開視窗回錯誤，不建立視窗（go-desktop-shell: Tray menu and window）
//	  Given 服務尚未回報任何網址
//	  When 從系統匣開啟視窗
//	  Then 回傳 ErrNotReady，沒有建立視窗
func Test_Console_OpenStatus_BeforeTheServiceIsReady(t *testing.T) {
	factory := &windowFactory{}
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return "" })

	err := console.OpenStatus()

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
	console := desktop.NewConsole(desktop.NewManager(factory.create), func() string { return base })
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
	notReady := desktop.NewConsole(desktop.NewManager((&windowFactory{}).create), func() string { return "" })
	launched := false
	notReadyErr := notReady.OpenBrowser(func(string) error { launched = true; return nil })

	ready := desktop.NewConsole(desktop.NewManager((&windowFactory{}).create), func() string { return "http://127.0.0.1:8765" })
	failure := errors.New("找不到瀏覽器")
	failedErr := ready.OpenBrowser(func(string) error { return failure })

	if !errors.Is(notReadyErr, desktop.ErrNotReady) || launched {
		t.Fatalf("not ready: err %v, launched %v", notReadyErr, launched)
	}
	if failedErr == nil || !errors.Is(failedErr, failure) || !strings.Contains(failedErr.Error(), "無法開啟瀏覽器") || !strings.Contains(failedErr.Error(), "找不到瀏覽器") {
		t.Fatalf("failed: err %v", failedErr)
	}
}
