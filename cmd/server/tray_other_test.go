//go:build !windows

package servercmd

import (
	"strings"
	"testing"
)

// Feature: 啟動旗標
//
//	Scenario: 非 Windows 帶 --tray 回明確錯誤（go-desktop-shell: Tray mode activation）
//	  Given 非 Windows 平台
//	  When 以 --tray 啟動
//	  Then 回傳說明只支援 Windows 的錯誤，不啟動任何服務
func Test_RunTray_NotWindows_IsExplicitError(t *testing.T) {
	err := runTray(t.Context(), startup{Tray: true, DBPath: "x.db"})

	if err == nil || !strings.Contains(err.Error(), "Windows") {
		t.Fatalf("err = %v", err)
	}
}
