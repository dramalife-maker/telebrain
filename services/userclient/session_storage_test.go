package userclient

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"telebrain/application/userclient/query"
	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	userclientdomain "telebrain/domain/userclient"

	"github.com/gotd/td/session"
)

// captureWarnings sends the default logger to a buffer until the test ends.
func captureWarnings(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buffer bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buffer
}

func validSession() *session.Data {
	return &session.Data{DC: 2, Addr: "149.154.167.50:443", AuthKey: make([]byte, authKeyLength), AuthKeyID: []byte("12345678")}
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: 無法解析的檔案視為沒有 session，登入照常進行並以新 session 覆寫；警告只寫檔名（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given session 檔是非 JSON 的位元組（Rust grammers 格式）
//	  When 以 session 儲存載入兩次，再存入新的 session
//	  Then 兩次載入都是 session.ErrNotFound；警告只出現一次、含檔名、不含檔案內容；存入後檔案是可讀的有效 session
func Test_SessionStorage_UnreadableFileIsNoSession_AndIsOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "telegram_user.gotd.session")
	if err := os.WriteFile(path, []byte("SQLite format 3\x00 secret-grammers-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	warnings := captureWarnings(t)
	storage := sessionStorage(path)
	loader := session.Loader{Storage: storage}

	_, first := loader.Load(t.Context())
	_, second := loader.Load(t.Context())
	saveErr := loader.Save(t.Context(), validSession())

	text := warnings.String()
	if !errors.Is(first, session.ErrNotFound) || !errors.Is(second, session.ErrNotFound) {
		t.Fatalf("loads: %v, %v", first, second)
	}
	if strings.Count(text, "telegram_user.gotd.session") != 1 || strings.Contains(text, "SQLite") || strings.Contains(text, "secret-grammers-bytes") || strings.Contains(text, filepath.Dir(path)) {
		t.Fatalf("warnings:\n%s", text)
	}
	if saveErr != nil || !(SessionFiles{}).Valid(path) {
		t.Fatalf("save %v, valid %v", saveErr, SessionFiles{}.Valid(path))
	}
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: 有效的檔案原樣載入且不警告；缺檔是 ErrNotFound 且不警告；較新版本的檔案不被當成沒有 session（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given 有效的 session、缺檔、版本號比支援的新的檔案
//	  When 載入
//	  Then 有效的得到同一把金鑰；缺檔回 ErrNotFound；新版本回 ErrVersionUnsupported 且檔案不變；全程沒有警告
func Test_SessionStorage_ReadableMissingAndNewerFiles(t *testing.T) {
	directory := t.TempDir()
	good, newer := filepath.Join(directory, "good"), filepath.Join(directory, "newer")
	if err := (&session.Loader{Storage: sessionStorage(good)}).Save(t.Context(), validSession()); err != nil {
		t.Fatal(err)
	}
	newerContent := []byte(`{"Version":99,"Data":{}}`)
	if err := os.WriteFile(newer, newerContent, 0o600); err != nil {
		t.Fatal(err)
	}
	warnings := captureWarnings(t)

	loaded, goodErr := (&session.Loader{Storage: sessionStorage(good)}).Load(t.Context())
	_, missingErr := (&session.Loader{Storage: sessionStorage(filepath.Join(directory, "missing"))}).Load(t.Context())
	_, newerErr := (&session.Loader{Storage: sessionStorage(newer)}).Load(t.Context())

	kept, _ := os.ReadFile(newer)
	if goodErr != nil || len(loaded.AuthKey) != authKeyLength || !errors.Is(missingErr, session.ErrNotFound) {
		t.Fatalf("good %v, missing %v", goodErr, missingErr)
	}
	if !errors.Is(newerErr, session.ErrVersionUnsupported) || !bytes.Equal(kept, newerContent) || warnings.Len() != 0 {
		t.Fatalf("newer %v, kept %q, warnings %q", newerErr, kept, warnings.String())
	}
}

// Feature: 使用者帳號 session 檔
//
//	Scenario: Rust 版留下的 telegram_user.session 不被讀也不被改；狀態回報需要登入（go-user-client-session-file: Session file is separate and tolerates unreadable content）
//	  Given 資料庫旁只有 Rust 版格式的 telegram_user.session，設定已啟用使用者帳號
//	  When 檢查 session 有效性、取狀態、以 Go 的 session 儲存載入
//	  Then session 無效、狀態是已設定但未連線；載入回 session.ErrNotFound；舊檔位元組與修改時間不變；沒有建立新檔
func Test_FormerRustSessionFile_IsIgnoredAndLeftAlone(t *testing.T) {
	directory := t.TempDir()
	former := filepath.Join(directory, "telegram_user.session")
	content := []byte("SQLite format 3\x00 grammers session")
	if err := os.WriteFile(former, content, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(former)
	if err != nil {
		t.Fatal(err)
	}
	path := SessionPath(filepath.Join(directory, "telebrain.db"))
	config := settingsdomain.NewFirstRunConfig()
	id := int32(12345)
	config.Inbox.UserClientConfigured, config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = true, &id, "hash"
	source := query.Source{
		SessionPath: path, Sessions: SessionFiles{}, Pending: userclientdomain.NewPending(), Hub: userclientdomain.NewHub(),
		Settings: &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
	}

	status := query.NewGetStatus(source).Handle(t.Context())
	_, loadErr := (&session.Loader{Storage: sessionStorage(path)}).Load(t.Context())

	after, statErr := os.Stat(former)
	kept, readErr := os.ReadFile(former)
	_, createdErr := os.Stat(path)
	if status.Connected || !status.Configured || !errors.Is(loadErr, session.ErrNotFound) {
		t.Fatalf("status %+v, load error %v", status, loadErr)
	}
	if statErr != nil || readErr != nil || !bytes.Equal(kept, content) || !after.ModTime().Equal(before.ModTime()) || !os.IsNotExist(createdErr) {
		t.Fatalf("former file: stat %v read %v kept %q, new file stat %v", statErr, readErr, kept, createdErr)
	}
}
