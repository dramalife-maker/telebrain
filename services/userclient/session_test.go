package userclient_test

import (
	"bytes"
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
//	  Then 只有合法的有效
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
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: session 檔在資料庫旁邊，檔名是 telegram_user.gotd.session，不是 Rust 版用的 telegram_user.session（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given 資料庫路徑
//	  When 取 session 路徑
//	  Then 是同一個目錄下的 telegram_user.gotd.session
func Test_SessionPath_IsTheGotdFileBesideTheDatabase(t *testing.T) {
	directory := t.TempDir()

	got := userclient.SessionPath(filepath.Join(directory, "telebrain.db"))

	if got != filepath.Join(directory, "telegram_user.gotd.session") {
		t.Fatalf("session path = %q", got)
	}
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: 新檔不存在而舊的 telegram_user.session 是 gotd 格式時，一次性改名為新檔；其他情況不動任何檔案（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given 資料庫旁的各種組合：舊檔是 gotd session、舊檔是 Rust 格式的位元組、新檔已存在（舊檔是 gotd session）、新檔已存在但不可讀、兩者都沒有
//	  When 啟動時沿用舊檔
//	  Then 只有「新檔不存在且舊檔是 gotd session」會改名（內容不變、舊檔消失、新檔有效）；其餘情況兩個檔案的位元組都不變、不建立新檔；沒有檔案時不出錯
func Test_AdoptFormerSession_Table(t *testing.T) {
	garbage := []byte("SQLite format 3\x00 grammers session")
	tests := []struct {
		name        string
		former, now []byte
		wantAdopted bool
	}{
		{name: "a gotd session under the old name", former: gotdSessionBytes(t), wantAdopted: true},
		{name: "a session of the Rust implementation", former: garbage},
		{name: "the new file exists", former: gotdSessionBytes(t), now: gotdSessionBytes(t)},
		{name: "the new file exists but is unreadable", former: gotdSessionBytes(t), now: garbage},
		{name: "no file at all"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			directory := t.TempDir()
			database := filepath.Join(directory, "telebrain.db")
			former, current := filepath.Join(directory, "telegram_user.session"), userclient.SessionPath(database)
			if testCase.former != nil {
				if err := os.WriteFile(former, testCase.former, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if testCase.now != nil {
				if err := os.WriteFile(current, testCase.now, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			adopted, err := userclient.AdoptFormerSession(database)

			formerBytes, formerErr := os.ReadFile(former)
			currentBytes, currentErr := os.ReadFile(current)
			if err != nil || adopted != testCase.wantAdopted {
				t.Fatalf("adopted %v, err %v", adopted, err)
			}
			if testCase.wantAdopted {
				if !os.IsNotExist(formerErr) || currentErr != nil || !bytes.Equal(currentBytes, testCase.former) || !(userclient.SessionFiles{}).Valid(current) {
					t.Fatalf("after adoption: former %v, current %v valid %v", formerErr, currentErr, userclient.SessionFiles{}.Valid(current))
				}
				return
			}
			if (testCase.former == nil) != os.IsNotExist(formerErr) || (testCase.former != nil && !bytes.Equal(formerBytes, testCase.former)) ||
				(testCase.now == nil) != os.IsNotExist(currentErr) || (testCase.now != nil && !bytes.Equal(currentBytes, testCase.now)) {
				t.Fatalf("files changed: former %q (%v), current %q (%v)", formerBytes, formerErr, currentBytes, currentErr)
			}
		})
	}
}

// gotdSessionBytes is the content of a valid gotd session file.
func gotdSessionBytes(t *testing.T) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "session")
	writeSession(t, path, make([]byte, 256))
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
