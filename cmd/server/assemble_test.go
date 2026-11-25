package servercmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/domain/userclient"
	"telebrain/environment"

	"github.com/gotd/td/session"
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

// Feature: 使用者帳號 session 檔
//
//	Scenario: 啟動時，新檔不存在而舊檔是 gotd session，改名為新檔；Rust 格式的舊檔不動（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given 資料庫旁的 telegram_user.session，一次是 gotd session、一次是 Rust 格式的位元組
//	  When 組裝伺服器
//	  Then 前者變成 telegram_user.gotd.session 且舊名消失；後者保持原樣、沒有新檔
func Test_Assemble_AdoptsAGotdSessionUnderTheFormerName(t *testing.T) {
	tests := []struct {
		name      string
		write     func(t *testing.T, path string)
		wantMoved bool
	}{
		{name: "gotd session", wantMoved: true, write: func(t *testing.T, path string) {
			loader := session.Loader{Storage: &session.FileStorage{Path: path}}
			if err := loader.Save(t.Context(), &session.Data{DC: 2, Addr: "149.154.167.50:443", AuthKey: make([]byte, 256), AuthKeyID: []byte("12345678")}); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "Rust session", write: func(t *testing.T, path string) {
			if err := os.WriteFile(path, []byte("SQLite format 3\x00 grammers"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			directory := t.TempDir()
			former := filepath.Join(directory, userclient.FormerSessionFileName)
			current := filepath.Join(directory, userclient.SessionFileName)
			testCase.write(t, former)

			app, cleanup, err := assemble(t.Context(), environment.Options{DBPath: filepath.Join(directory, "telebrain.db")})
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()

			_, formerErr := os.Stat(former)
			_, currentErr := os.Stat(current)
			if app == nil || testCase.wantMoved != os.IsNotExist(formerErr) || testCase.wantMoved != (currentErr == nil) {
				t.Fatalf("former %v, current %v", formerErr, currentErr)
			}
		})
	}
}
