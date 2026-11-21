package assets_test

import (
	"bytes"
	"testing"

	"telebrain/assets"
)

// Feature: 系統匣圖示
//
//	Scenario: 內嵌的章魚圖示是有效的 ICO（go-desktop-shell: Tray menu and window）
//	  Given 內嵌的 icon.ico
//	  When 讀取系統匣圖示
//	  Then 取得非空的 ICO 資料（開頭為 ICO 標頭）
func Test_TrayIcon_IsAnIcoFile(t *testing.T) {
	icon, err := assets.TrayIcon()

	if err != nil || len(icon) < 6 || !bytes.Equal(icon[:4], []byte{0, 0, 1, 0}) {
		t.Fatalf("icon length %d, err %v", len(icon), err)
	}
}
