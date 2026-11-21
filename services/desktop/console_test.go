package desktop_test

import (
	"errors"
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
