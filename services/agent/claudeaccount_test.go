package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

type providersStub []settingsdomain.ProviderConfig

func (stub providersStub) Providers(context.Context) ([]settingsdomain.ProviderConfig, error) {
	return stub, nil
}

func writeAccountFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	fakeCredentials = `{"claudeAiOauth":{"accessToken":"fake-access-token","refreshToken":"fake-refresh-token","subscriptionType":"max"}}`
	fakeProfile     = `{"oauthAccount":{"emailAddress":"work@example.com","displayName":"Work"},"userID":"fake-user-id"}`
)

// Feature: Claude 帳號狀態
//
//	Scenario: 帳號資料夾的登入狀態（claude-account-dir: Account state API）
//	  Given 暫存資料夾裡的假檔案
//	  When 讀帳號狀態
//	  Then 有 email 與方案、沒有 email、沒登入、API key 各自回對應的 state；回應裡沒有任何 token
func Test_Prober_ClaudeAccounts_States(t *testing.T) {
	root := t.TempDir()
	signedIn := filepath.Join(root, "signed-in")
	writeAccountFile(t, signedIn, ".credentials.json", fakeCredentials)
	writeAccountFile(t, signedIn, ".claude.json", fakeProfile)
	noEmail := filepath.Join(root, "no-email")
	writeAccountFile(t, noEmail, ".credentials.json", fakeCredentials)
	empty := filepath.Join(root, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	writeAccountFile(t, filepath.Join(home, ".claude"), ".credentials.json", `{"claudeAiOauth":{"subscriptionType":"pro"}}`)
	writeAccountFile(t, home, ".claude.json", `{"oauthAccount":{"emailAddress":"default@example.com"}}`)

	prober := NewProber(ProberOptions{
		Home: func() (string, error) { return home, nil },
		Providers: providersStub{
			{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: "default"},
			{ID: 2, Kind: settingsdomain.ProfileClaudeCode, Name: "work", ConfigDir: signedIn},
			{ID: 3, Kind: settingsdomain.ProfileClaudeCode, Name: "no email", ConfigDir: noEmail},
			{ID: 4, Kind: settingsdomain.ProfileClaudeCode, Name: "empty", ConfigDir: empty},
			{ID: 5, Kind: settingsdomain.ProfileClaudeCode, Name: "key", ConfigDir: empty, Env: settingsdomain.EnvVars{"anthropic_api_key": "fake-key"}},
			{ID: 6, Kind: settingsdomain.ProfileCodex, Name: "codex"},
		},
	})
	accounts, err := prober.ClaudeAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []settingsdomain.ClaudeAccount{
		{ProviderID: 1, State: settingsdomain.ClaudeSignedIn, Email: "default@example.com", Plan: "pro"},
		{ProviderID: 2, State: settingsdomain.ClaudeSignedIn, Email: "work@example.com", Plan: "max"},
		{ProviderID: 3, State: settingsdomain.ClaudeSignedInNoEmail, Plan: "max"},
		{ProviderID: 4, State: settingsdomain.ClaudeNotSignedIn},
		{ProviderID: 5, State: settingsdomain.ClaudeAPIKey},
	}
	if len(accounts) != len(want) {
		t.Fatalf("accounts = %+v", accounts)
	}
	for index := range want {
		if accounts[index] != want[index] {
			t.Errorf("accounts[%d] = %+v, want %+v", index, accounts[index], want[index])
		}
	}
	body, err := json.Marshal(accounts)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"fake-access-token", "fake-refresh-token", "fake-user-id", "fake-key", "Work"} {
		if strings.Contains(string(body), secret) {
			t.Errorf("response holds %q: %s", secret, body)
		}
	}
}

// Feature: Claude 帳號狀態
//
//	Scenario: 預設帳號的檔案缺漏（claude-account-dir: Account state API）
//	  Given 家目錄沒有任何 Claude 檔案
//	  When 讀資料夾空白的 Provider 狀態
//	  Then 回「還沒登入」
func Test_Prober_ClaudeAccounts_BlankFolderWithoutLogin(t *testing.T) {
	home := t.TempDir()
	prober := NewProber(ProberOptions{Home: func() (string, error) { return home, nil }})
	accounts, err := prober.ClaudeAccounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(accounts) == 0 || accounts[0].State != settingsdomain.ClaudeNotSignedIn {
		t.Fatalf("accounts = %+v", accounts)
	}
}

// Feature: Claude 帳號資料夾
//
//	Scenario: 沒有登入的 Claude Provider 不啟動（claude-account-dir: A Claude Provider without a login does not start）
//	  Given 帳號資料夾沒有 .credentials.json
//	  When 啟動前檢查
//	  Then 錯誤指出 Provider 名稱與資料夾；有 .credentials.json 或 Provider 有 API key 就通過
func Test_ClaudeLoginCheck(t *testing.T) {
	dir := t.TempDir()
	launch := settingsdomain.Launch{Name: "work", ConfigDir: dir}
	err := claudeLoginCheck(launch)()
	if err == nil || !strings.Contains(err.Error(), "work") || !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "還沒登入") {
		t.Fatalf("check without login = %v", err)
	}
	apiKey := launch
	apiKey.Env = []string{"ANTHROPIC_API_KEY=fake-key"}
	if err := claudeLoginCheck(apiKey)(); err != nil {
		t.Fatalf("check with an API key = %v", err)
	}
	writeAccountFile(t, dir, ".credentials.json", fakeCredentials)
	if err := claudeLoginCheck(launch)(); err != nil {
		t.Fatalf("check with a login = %v", err)
	}
}

// Feature: Claude 帳號資料夾
//
//	Scenario: 網路路徑的帳號資料夾不啟動也不讀檔（claude-account-dir: Network folder is refused）
//	  Given Windows 上資料夾是網路路徑的 Provider（即使有 API key 環境變數）
//	  When 啟動前檢查、讀帳號狀態
//	  Then 檢查回錯誤、狀態是還沒登入（狀態讀取不碰這個路徑）
func Test_ClaudeAccount_NetworkFolderIsRefused(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("network paths are a Windows form")
	}
	provider := settingsdomain.ProviderConfig{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: "網路", ConfigDir: `//server/share`, Env: settingsdomain.EnvVars{"ANTHROPIC_API_KEY": "fake-key"}}
	err := claudeLoginCheck(provider.Launch())()
	if err == nil || !strings.Contains(err.Error(), "網路") || !strings.Contains(err.Error(), "不是本機磁碟") {
		t.Fatalf("check = %v", err)
	}
	provider.Env = nil
	if account := readClaudeAccount(provider, t.TempDir()); account.State != settingsdomain.ClaudeNotSignedIn {
		t.Fatalf("account = %+v", account)
	}
}
