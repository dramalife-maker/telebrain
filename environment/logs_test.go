package environment_test

import (
	"path/filepath"
	"testing"
	"time"

	"telebrain/environment"
)

// Feature: 日誌檔位置與檔名
//
//	Scenario: 日誌目錄在資料庫旁，檔名依台灣日期輪替（go-desktop-shell: Tray-mode logs and failures）
//	  Given 資料庫路徑與一個 UTC 時刻（台灣已是隔天）
//	  When 取得日誌目錄與檔名
//	  Then 目錄是資料庫所在目錄下的 logs，檔名是 telebrain.log. 加台灣日期
func Test_LogLocation(t *testing.T) {
	database := filepath.Join("D:", "data", "telebrain.db")
	instant := time.Date(2026, 11, 21, 17, 30, 0, 0, time.UTC)

	if got := environment.LogsDirectory(database); got != filepath.Join("D:", "data", "logs") {
		t.Fatalf("directory = %q", got)
	}
	if got := environment.LogFileName(instant); got != "telebrain.log.2026-11-22" {
		t.Fatalf("file name = %q", got)
	}
	if got := environment.LogsDirectory("telebrain.db"); got != "logs" {
		t.Fatalf("relative directory = %q", got)
	}
}
