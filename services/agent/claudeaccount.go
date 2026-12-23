package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	settingsdomain "telebrain/domain/settings"
)

const (
	claudeCredentialsFile = ".credentials.json"
	claudeAccountFile     = ".claude.json"
)

// hasClaudeAPIKey is whether the environment variables of the provider hold a key Claude Code signs in with.
func hasClaudeAPIKey(env settingsdomain.EnvVars) bool {
	for name, value := range env {
		if (strings.EqualFold(name, "ANTHROPIC_API_KEY") || strings.EqualFold(name, "ANTHROPIC_AUTH_TOKEN")) && strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}

// readClaudeAccount is the account of a claude-code provider. The email is read from oauthAccount.emailAddress of
// .claude.json and the plan from claudeAiOauth.subscriptionType of .credentials.json, in the account folder, or for a
// blank folder in the home folder and in <home>/.claude. No other field of either file leaves this function.
func readClaudeAccount(provider settingsdomain.ProviderConfig, home string) settingsdomain.ClaudeAccount {
	account := settingsdomain.ClaudeAccount{ProviderID: provider.ID, State: settingsdomain.ClaudeNotSignedIn}
	if hasClaudeAPIKey(provider.Env) {
		account.State = settingsdomain.ClaudeAPIKey
		return account
	}
	accountFile, credentialsFile := filepath.Join(home, claudeAccountFile), filepath.Join(home, ".claude", claudeCredentialsFile)
	if strings.TrimSpace(provider.ConfigDir) != "" {
		dir, local := settingsdomain.ExpandConfigDir(provider.ConfigDir)
		if !local {
			return account
		}
		accountFile, credentialsFile = filepath.Join(dir, claudeAccountFile), filepath.Join(dir, claudeCredentialsFile)
	}
	var credentials struct {
		ClaudeAiOauth *struct {
			SubscriptionType string `json:"subscriptionType"`
		} `json:"claudeAiOauth"`
	}
	if readJSONFile(credentialsFile, &credentials) != nil || credentials.ClaudeAiOauth == nil {
		return account
	}
	account.Plan = strings.TrimSpace(credentials.ClaudeAiOauth.SubscriptionType)
	var profile struct {
		OauthAccount *struct {
			EmailAddress string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if readJSONFile(accountFile, &profile) == nil && profile.OauthAccount != nil {
		account.Email = strings.TrimSpace(profile.OauthAccount.EmailAddress)
	}
	account.State = settingsdomain.ClaudeSignedIn
	if account.Email == "" {
		account.State = settingsdomain.ClaudeSignedInNoEmail
	}
	return account
}

// readJSONFile decodes the file into into; a missing or unreadable file is an error and nothing of it is kept.
func readJSONFile(path string, into any) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, into)
}

// claudeLoginCheck is the check made before an agent of a provider with an account folder starts: the folder must hold
// .credentials.json, or the provider an API key. Nothing else is read.
func claudeLoginCheck(launch settingsdomain.Launch) func() error {
	return func() error {
		if launch.ConfigDirRefused {
			return fmt.Errorf("AI Provider「%s」的帳號資料夾 %s 不是本機磁碟的絕對路徑，不會啟動", launch.Name, launch.ConfigDir)
		}
		for _, entry := range launch.Env {
			if name, value, _ := strings.Cut(entry, "="); hasClaudeAPIKey(settingsdomain.EnvVars{name: value}) {
				return nil
			}
		}
		if _, err := os.Stat(filepath.Join(launch.ConfigDir, claudeCredentialsFile)); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("AI Provider「%s」的帳號資料夾 %s 還沒登入（沒有 %s）；請先在終端機用這個資料夾登入 Claude Code", launch.Name, launch.ConfigDir, claudeCredentialsFile)
			}
			return fmt.Errorf("AI Provider「%s」的帳號資料夾 %s 讀不到：%w", launch.Name, launch.ConfigDir, err)
		}
		return nil
	}
}

// ClaudeAccounts implements settings.ClaudeAccountReader.
func (prober *Prober) ClaudeAccounts(ctx context.Context) ([]settingsdomain.ClaudeAccount, error) {
	config, err := prober.stored(ctx)
	if err != nil {
		return nil, fmt.Errorf("讀不到 AI Provider 設定：%w", err)
	}
	home, homeErr := prober.home()
	accounts := []settingsdomain.ClaudeAccount{}
	for _, provider := range config.Providers {
		if provider.Kind != settingsdomain.ProfileClaudeCode {
			continue
		}
		if homeErr != nil && strings.TrimSpace(provider.ConfigDir) == "" && !hasClaudeAPIKey(provider.Env) {
			accounts = append(accounts, settingsdomain.ClaudeAccount{ProviderID: provider.ID, State: settingsdomain.ClaudeNotSignedIn})
			continue
		}
		accounts = append(accounts, readClaudeAccount(provider, home))
	}
	return accounts, nil
}

var _ settingsdomain.ClaudeAccountReader = (*Prober)(nil)
