package permission_test

import (
	"testing"

	"telebrain/domain/permission"
)

// Feature: 機密檔
//
//	Scenario: 依路徑名稱判斷機密檔，不分大小寫（go-inbox-advice: Untrusted turns cannot read secret files）
//	  Given 資料庫、登入 session、環境設定、logs 與 webview 底下的路徑，以及一般專案檔
//	  When 判斷是否為機密檔
//	  Then 前四類是機密檔，含大小寫、結尾的點與空白、NTFS 資料流寫法；一般檔案不是
func Test_IsSecretFile_Table(t *testing.T) {
	secret := []string{
		"/p/telebrain.db", "/p/a.db-wal", "/p/a.db-shm", "/p/a.db.bak-20261101", "/p/old.brain-replied",
		"/p/me.session", "/p/me.session.tmp", "/p/telegram_user.session-journal", "/p/data/telegram_user_2.session.bak",
		"/p/.env", "/p/web/.env.local",
		"/p/logs/app.txt", "/p/logs", "/p/controllers/logs/handler.go", "/p/webview/Default/Cookies",
		`C:\p\telebrain.db`, `C:\p\Logs\telebrain.log.2026-11-30`, `C:\p\WebView\x`,
		"/p/TELEBRAIN.DB", "/p/.Env", "/p/Me.SESSION",
		"/p/telebrain.db.", "/p/telebrain.db ", "/p/logs./app.txt",
		"/p/account.session::$DATA", `C:\p\ACCOUN~1.SES::$DATA`, "/p/main.go:hidden",
	}
	plain := []string{
		"/p/README.md", "/p/main.go", `C:\p\main.go`, "/p/db.go", "/p/database/schema.sql", "/p/x.dbx", "/p/db",
		"/p/environment/env.go", "/p/.envrc", "/p/env", "/p/session.go", "/p/sessions/list.go",
		"/p/logs.go", "/p/catalogs/a.txt", "/p/webviews/a.txt", "/p/telegram_user.go",
	}
	for _, path := range secret {
		if !permission.IsSecretFile(path) {
			t.Errorf("%q is not treated as secret", path)
		}
	}
	for _, path := range plain {
		if permission.IsSecretFile(path) {
			t.Errorf("%q is treated as secret", path)
		}
	}
}

// Feature: 機密檔
//
//	Scenario: 搜尋的檔名篩選只有在確定排除該檔時才算沒涵蓋（go-inbox-advice: Untrusted turns cannot read secret files）
//	  Given 單一的檔名樣式，以及含目錄、否定、多個樣式或其他語法的篩選
//	  When 判斷是否可能涵蓋某個檔名
//	  Then 單一樣式依檔名比對（不分大小寫）；沒有篩選或其他寫法一律視為涵蓋
func Test_FilterMayMatch_Table(t *testing.T) {
	tests := []struct {
		filter, name string
		want         bool
	}{
		{"*.go", "main.go", true}, {"*.go", "telebrain.db", false}, {"*.DB", "telebrain.db", true}, {"*.db", "TELEBRAIN.DB", true},
		{"tele?rain.*", "telebrain.db", true}, {"README.md", ".env", false}, {"*", ".env", true}, {"", ".env", true},
		{"**/*.go", ".env", true}, {"src/*.go", ".env", true}, {"*.go *.db", "telebrain.db", true}, {"*.go,*.db", "telebrain.db", true},
		{"!*.md", ".env", true}, {"[t]elebrain.db", "x.go", true}, {`*.go\`, "x.db", true},
	}
	for _, test := range tests {
		if got := permission.FilterMayMatch(test.filter, test.name); got != test.want {
			t.Errorf("FilterMayMatch(%q, %q) = %v, want %v", test.filter, test.name, got, test.want)
		}
	}
}
