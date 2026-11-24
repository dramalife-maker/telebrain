package servercmd

import (
	"path/filepath"
	"strings"
	"testing"

	"telebrain/environment"
)

// Feature: 收件匣測試 feed 啟動驗證
//
//	Scenario: TELEBRAIN_INBOX_TEST_FEED_URL 不合法時啟動失敗並點名變數（go-inbox-capture: Inbox test feed parity）
//	  Given 環境變數為非 http(s) 網址
//	  When 組裝伺服器
//	  Then 回傳的錯誤含變數名稱，且沒有留下資料庫檔
func Test_Assemble_RejectsAnInvalidInboxTestFeedURL(t *testing.T) {
	t.Setenv(environment.EnvInboxTestFeedURL, "ftp://example.test/feed")
	database := filepath.Join(t.TempDir(), "telebrain.db")

	app, cleanup, err := assemble(t.Context(), environment.Options{DBPath: database})

	if err == nil || !strings.Contains(err.Error(), environment.EnvInboxTestFeedURL) || app != nil || cleanup != nil {
		t.Fatalf("assemble = %v, %v, %v", app, cleanup != nil, err)
	}
	if matches, _ := filepath.Glob(database + "*"); len(matches) != 0 {
		t.Fatalf("database files left behind: %v", matches)
	}
}
