package userclient_test

import (
	"os"
	"path/filepath"
	"testing"

	"telebrain/services/userclient"

	"github.com/gotd/td/session"
)

func writeSession(t *testing.T, path string, key []byte) {
	t.Helper()
	loader := session.Loader{Storage: &session.FileStorage{Path: path}}
	if err := loader.Save(t.Context(), &session.Data{DC: 2, Addr: "149.154.167.50:443", AuthKey: key, AuthKeyID: []byte("12345678")}); err != nil {
		t.Fatal(err)
	}
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: 只有 gotd 格式且帶授權金鑰的檔案是有效 session；缺檔、亂碼、Rust 的 grammers 檔、沒有金鑰都無效（go-user-client: User-client login API parity）
//	  Given 一個合法的 session、沒有金鑰的 session、亂碼檔、空檔、缺檔
//	  When 檢查是否有效
//	  Then 只有合法的有效；路徑在資料庫旁邊的 telegram_user.session
func Test_SessionFiles_Valid(t *testing.T) {
	directory := t.TempDir()
	good, keyless, garbage, empty := filepath.Join(directory, "good"), filepath.Join(directory, "keyless"), filepath.Join(directory, "garbage"), filepath.Join(directory, "empty")
	writeSession(t, good, make([]byte, 256))
	writeSession(t, keyless, nil)
	if err := os.WriteFile(garbage, []byte("SQLite format 3\x00 not a gotd session"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	files := userclient.SessionFiles{}

	if !files.Valid(good) || files.Valid(keyless) || files.Valid(garbage) || files.Valid(empty) || files.Valid(filepath.Join(directory, "missing")) {
		t.Fatal("session validity")
	}
	if got := userclient.SessionPath(filepath.Join(directory, "telebrain.db")); got != filepath.Join(directory, "telegram_user.session") {
		t.Fatalf("session path = %q", got)
	}
}
