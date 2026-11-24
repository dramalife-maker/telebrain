//go:build windows

package desktop_test

import (
	"fmt"
	"os"
	"testing"
	"time"

	"telebrain/services/desktop"

	"golang.org/x/sys/windows/registry"
)

// tempKeyPath is a subkey of HKCU\Software that only this test uses; it is removed when the test ends.
func tempKeyPath(t *testing.T) string {
	t.Helper()
	path := fmt.Sprintf(`Software\telebrain-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, path) })
	return path
}

// Feature: 登入時自動啟動
//
//	Scenario: 實際的登錄機碼寫入、讀回、移除（go-desktop-shell: Auto-start on login）
//	  Given 只有這個測試使用的暫存子機碼（不是真實的 Run 機碼）
//	  When 以真實的登錄實作勾選、讀取、取消
//	  Then 值是「"路徑" --tray」、讀得回來；取消後不存在；結束後暫存機碼被刪除
func Test_RunKey_WritesReadsAndRemovesTheValue(t *testing.T) {
	path := tempKeyPath(t)
	autoStart := desktop.NewAutoStart(desktop.NewRunKey(path), executable)

	setErr := autoStart.Set(true)
	enabled, enabledErr := autoStart.Enabled()
	key, openErr := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	var stored string
	if openErr == nil {
		stored, _, _ = key.GetStringValue("telebrain")
		_ = key.Close()
	}
	clearErr := autoStart.Set(false)
	enabledAfter, _ := autoStart.Enabled()
	secondClearErr := autoStart.Set(false)

	if setErr != nil || enabledErr != nil || !enabled || stored != `"C:\Program Files\telebrain\telebrain.exe" --tray` {
		t.Fatalf("set: %v, enabled %v (%v), stored %q", setErr, enabled, enabledErr, stored)
	}
	if clearErr != nil || enabledAfter || secondClearErr != nil {
		t.Fatalf("clear: %v, enabled %v, second %v", clearErr, enabledAfter, secondClearErr)
	}
}

// Feature: 登入時自動啟動
//
//	Scenario: 機碼不存在時視為未啟用（go-desktop-shell: Auto-start on login）
//	  Given 不存在的暫存子機碼
//	  When 讀取啟用狀態
//	  Then 回傳未啟用且沒有錯誤，也沒有建立機碼
func Test_RunKey_MissingKey_IsDisabled(t *testing.T) {
	path := tempKeyPath(t)

	enabled, err := desktop.NewAutoStart(desktop.NewRunKey(path), executable).Enabled()

	_, openErr := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil || enabled || openErr == nil {
		t.Fatalf("enabled %v, err %v, open err %v", enabled, err, openErr)
	}
}
