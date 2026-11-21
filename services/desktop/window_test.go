package desktop_test

import (
	"testing"

	"telebrain/services/desktop"
)

// fakeWindow records what the manager asks of the native window.
type fakeWindow struct {
	visible    bool
	shows      int
	focuses    int
	navigated  []string
	startedURL string
}

func (window *fakeWindow) Show()             { window.visible, window.shows = true, window.shows+1 }
func (window *fakeWindow) Hide()             { window.visible = false }
func (window *fakeWindow) Focus()            { window.focuses++ }
func (window *fakeWindow) Navigate(u string) { window.navigated = append(window.navigated, u) }
func (window *fakeWindow) IsVisible() bool   { return window.visible }

type windowFactory struct{ created []*fakeWindow }

func (factory *windowFactory) create(url string) desktop.Window {
	window := &fakeWindow{startedURL: url}
	factory.created = append(factory.created, window)
	return window
}

const statusURL = "http://127.0.0.1:8765/?view=status"

// Feature: 視窗管理
//
//	Scenario: 關閉只隱藏，重開沿用同一個視窗（go-desktop-shell: Tray menu and window）
//	  Given 已顯示的視窗
//	  When 從標題列關閉後再開啟
//	  Then 只建立過一個視窗，重開時它被顯示並聚焦
func Test_Manager_CloseHidesAndReopenReusesTheWindow(t *testing.T) {
	factory := &windowFactory{}
	manager := desktop.NewManager(factory.create)
	manager.Open(statusURL)

	manager.Hide()
	manager.Open(statusURL)

	window := factory.created[0]
	if len(factory.created) != 1 || !window.visible || window.shows != 2 || window.focuses != 2 {
		t.Fatalf("windows %d, visible %v, shows %d, focuses %d", len(factory.created), window.visible, window.shows, window.focuses)
	}
}

// Feature: 視窗管理
//
//	Scenario: 已顯示時只聚焦，不新建也不重新顯示（go-desktop-shell: Tray menu and window）
//	  Given 已顯示的視窗
//	  When 再開啟一次
//	  Then 沒有新視窗，沒有再呼叫 Show，焦點被取走
func Test_Manager_OpenWhileVisible_OnlyFocuses(t *testing.T) {
	factory := &windowFactory{}
	manager := desktop.NewManager(factory.create)
	manager.Open(statusURL)

	manager.Open(statusURL)

	window := factory.created[0]
	if len(factory.created) != 1 || window.shows != 1 || window.focuses != 2 || len(window.navigated) != 0 {
		t.Fatalf("windows %d, shows %d, focuses %d, navigated %v", len(factory.created), window.shows, window.focuses, window.navigated)
	}
}

// Feature: 視窗管理
//
//	Scenario: 網址不同才導向（go-desktop-shell: Tray menu and window）
//	  Given 載入 status 頁的視窗
//	  When 以相同網址開啟，再以設定頁網址開啟
//	  Then 第一次不導向；第二次導向設定頁一次；新視窗從頭就載入第一個網址
func Test_Manager_Open_NavigatesOnlyWhenTheURLDiffers(t *testing.T) {
	factory := &windowFactory{}
	manager := desktop.NewManager(factory.create)
	manager.Open(statusURL)
	manager.Open(statusURL)
	settingsURL := "http://127.0.0.1:8765/?view=settings"

	manager.Open(settingsURL)

	window := factory.created[0]
	if window.startedURL != statusURL || len(window.navigated) != 1 || window.navigated[0] != settingsURL {
		t.Fatalf("started at %q, navigated %v", window.startedURL, window.navigated)
	}
}

// Feature: 視窗管理
//
//	Scenario: 沒有視窗時隱藏不做事（go-desktop-shell: Tray menu and window）
//	  Given 還沒開過視窗
//	  When 呼叫 Hide
//	  Then 不建立視窗也不出錯
func Test_Manager_HideWithoutAWindow_IsHarmless(t *testing.T) {
	factory := &windowFactory{}
	manager := desktop.NewManager(factory.create)

	manager.Hide()

	if len(factory.created) != 0 {
		t.Fatalf("windows created: %d", len(factory.created))
	}
}
