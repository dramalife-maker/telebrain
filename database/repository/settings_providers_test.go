package repository

import (
	"bytes"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	settingsdomain "telebrain/domain/settings"
)

func storedProviders(t *testing.T, repository *SettingsRepository) []string {
	t.Helper()
	var rows []string
	err := repository.db.Raw(`SELECT id || '|' || kind || '|' || name || '|' || command || '|' || ifnull(args_json, 'NULL') || '|' || env_json FROM providers ORDER BY id`).Scan(&rows).Error
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// Feature: AI Provider 儲存
//
//	Scenario: 欄位照語意寫入（settings-sqlite-store: Agent args null means profile defaults）
//	  Given 指令空白且 args 為 nil、args 為空清單、名稱前後有空格的 Provider
//	  When 儲存
//	  Then nil 存成 NULL、空清單存成 []、名稱與指令去空白、沒有環境變數存成 {}
//
// spectra-scenario: settings-sqlite-store / Null args_json uses kind defaults
func Test_SettingsRepository_Save_Providers_KeepsMeaning(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Providers = []settingsdomain.ProviderConfig{
		{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: " Claude Code "},
		{ID: 6, Kind: settingsdomain.ProfileCodex, Name: "Codex (2)", Command: "  codex-work  ", Args: []string{}, Env: settingsdomain.EnvVars{"CODEX_HOME": " spaced "}},
	}

	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	want := []string{"1|claude-code|Claude Code||NULL|{}", `6|codex|Codex (2)|codex-work|[]|{"CODEX_HOME":" spaced "}`}
	if got := storedProviders(t, repository); !reflect.DeepEqual(got, want) {
		t.Fatalf("providers = %v", got)
	}
}

// Feature: AI Provider 儲存
//
//	Scenario: Provider 以 upsert 寫入，不先全刪
//	  Given 已儲存設定，並記錄之後 providers 的每一次刪除
//	  When 原樣再存一次，再改一個 Provider 的指令後儲存
//	  Then 沒有任何 Provider 被刪除，改過的值寫進原本那一列
func Test_SettingsRepository_Save_Providers_AreUpserted(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{
		"CREATE TABLE provider_deletes (id INTEGER)",
		"CREATE TRIGGER record_provider_delete AFTER DELETE ON providers BEGIN INSERT INTO provider_deletes VALUES (old.id); END",
	} {
		if err := repository.db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	config.Providers[4].Command = "codex-home"
	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("third Save: %v", err)
	}

	var deleted []int64
	if err := repository.db.Raw("SELECT id FROM provider_deletes").Scan(&deleted).Error; err != nil {
		t.Fatal(err)
	}
	got := storedProviders(t, repository)
	if len(deleted) != 0 || len(got) != 5 || got[4] != "6|codex|Codex (2)|codex-home|[]|{}" {
		t.Fatalf("deleted %v providers %v", deleted, got)
	}
}

// Feature: AI Provider 儲存
//
//	Scenario: 同一次儲存可以新增、移除 Provider 並移動 agent
//	  Given 已儲存設定與參照 codex agent 的 session
//	  When 一次儲存新增一個 Provider、把 codex agent 移過去、移除它原本的 Provider
//	  Then 儲存成功，agent 指到新的 Provider，session 仍參照 codex agent
//	  And 再一次儲存同時移除 agent 與它的 Provider 也成功
func Test_SettingsRepository_Save_Providers_MovesAndRemoves(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	seedSessions(t, repository)
	config.Providers = append(config.Providers[:4:4], settingsdomain.ProviderConfig{ID: 7, Kind: settingsdomain.ProfileCodex, Name: "Codex (3)", Env: settingsdomain.EnvVars{}})
	moved := config.Agents["codex"]
	moved.ProviderID = 7
	config.Agents["codex"] = moved

	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("move: %v", err)
	}
	result, err := repository.Load(ctx)
	if err != nil || result.Config.Agents["codex"].ProviderID != 7 || len(result.Config.Providers) != 5 || result.Config.Providers[4].ID != 7 {
		t.Fatalf("Load = %+v %v", result.Config, err)
	}
	if rows := readSessions(t, repository); rows[1].Agent == nil || *rows[1].Agent != "codex" {
		t.Fatalf("sessions = %+v", rows)
	}

	delete(config.Agents, "codex")
	config.Providers = config.Providers[:4]
	if err := repository.Save(ctx, config); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if got := storedProviders(t, repository); len(got) != 4 {
		t.Fatalf("providers = %v", got)
	}
}

// Feature: AI Provider 儲存
//
//	Scenario: 指到不存在 Provider 的 agent 讓整次儲存回滾（settings-sqlite-store: Agents reference a provider）
//	  Given 已儲存設定
//	  When 儲存改了聊天 token 且有 agent 指到不存在的 Provider
//	  Then 回錯誤，已儲存的設定不變
//
// spectra-scenario: settings-sqlite-store / Unknown provider rejected
func Test_SettingsRepository_Save_UnknownProvider_ChangesNothing(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	before, err := repository.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	config.Chat.Token = "999:OTHER"
	config.Agents["codex"] = settingsdomain.AgentConfig{ProviderID: 99}

	saveErr := repository.Save(ctx, config)

	after, err := repository.Load(ctx)
	if saveErr == nil || err != nil || !reflect.DeepEqual(after.Config, before.Config) {
		t.Fatalf("save %v load %v\n%+v", saveErr, err, after.Config)
	}
}

// Feature: Provider 環境變數是機密
//
//	Scenario: 儲存與載入時 log 沒有環境變數的值（settings-sqlite-store: Provider environment variables are secrets）
//	  Given 打開 GORM debug log 的 repository，log 導到記憶體
//	  When 儲存帶環境變數的設定、再載入，並讓一次儲存因名稱重複而失敗
//	  Then log 有寫 providers 的敘述，沒有任何環境變數的值，錯誤訊息也沒有
func Test_SettingsRepository_Logs_NeverCarryEnvironmentValues(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	debug := NewSettingsRepository(repository.db.Debug())
	config := buildStoredConfig()
	config.Providers[0].Env = settingsdomain.EnvVars{"ANTHROPIC_API_KEY": "sk-first-secret"}

	if err := debug.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	config.Providers[0].Env = settingsdomain.EnvVars{"ANTHROPIC_API_KEY": "sk-second-secret"}
	if err := debug.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	if _, err := debug.Load(ctx); err != nil {
		t.Fatal(err)
	}
	config.Providers[4].Name = config.Providers[0].Name
	duplicateErr := debug.Save(ctx, config)

	if duplicateErr == nil || !strings.Contains(logged.String(), "providers") {
		t.Fatalf("error %v log %q", duplicateErr, logged.String())
	}
	for _, secret := range []string{"sk-first-secret", "sk-second-secret", "claude-work"} {
		if strings.Contains(logged.String(), secret) || strings.Contains(duplicateErr.Error(), secret) {
			t.Fatalf("%s is exposed: %v\n%s", secret, duplicateErr, logged.String())
		}
	}
}

// Feature: AI Provider 儲存
//
//	Scenario: 換名之後的寫入失敗時名稱完整還原（settings-sqlite-store: Provider saves never fail with a server error）
//	  Given 已儲存設定
//	  When 一次儲存改了兩個 Provider 的名稱，並有 agent 指到不存在的 Provider
//	  Then 回錯誤，存下的 Provider 與儲存前逐列相同，沒有暫時名稱
func Test_SettingsRepository_Save_FailedRename_KeepsTheNames(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	before := storedProviders(t, repository)
	config.Providers[0].Name, config.Providers[4].Name = config.Providers[4].Name, config.Providers[0].Name
	config.Agents["codex"] = settingsdomain.AgentConfig{ProviderID: 99}

	saveErr := repository.Save(ctx, config)

	if after := storedProviders(t, repository); saveErr == nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("save %v\n%v\n%v", saveErr, before, after)
	}
}

// Feature: Claude Provider 的帳號資料夾
//
//	Scenario: 帳號資料夾存進 providers.config_dir（去掉前後空白）並原樣讀回；改回空白就清掉；其他種類的 Provider 填了會被資料表擋下
//	  Given 帶資料夾的 claude-code Provider
//	  When 儲存、讀回、改成空白再儲存，最後直接在 codex 那列寫資料夾
//	  Then 讀回的資料夾沒有空白、資料表那欄是同一個值；清掉後是空字串；直接寫 codex 的資料夾被 CHECK 擋下
//
// spectra-scenario: settings-sqlite-store / Work account launches with its folder
func Test_SettingsRepository_Save_Providers_ConfigDir(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Providers = []settingsdomain.ProviderConfig{
		{ID: 1, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude（工作）", ConfigDir: `  C:\Users\me\.claude-work  `},
		{ID: 6, Kind: settingsdomain.ProfileCodex, Name: "Codex (2)"},
	}
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	loaded, err := repository.Load(ctx)
	var stored []string
	_ = repository.db.Raw(`SELECT config_dir FROM providers ORDER BY id`).Scan(&stored).Error
	config.Providers[0].ConfigDir = ""
	saveErr := repository.Save(ctx, config)
	cleared, _ := repository.Providers(ctx)
	codexErr := repository.db.Exec(`UPDATE providers SET config_dir = 'C:\x' WHERE id = 6`).Error

	if err != nil || loaded.Config.Providers[0].ConfigDir != `C:\Users\me\.claude-work` || !reflect.DeepEqual(stored, []string{`C:\Users\me\.claude-work`, ""}) {
		t.Fatalf("loaded %q (%v), stored %q", loaded.Config.Providers[0].ConfigDir, err, stored)
	}
	if saveErr != nil || cleared[0].ConfigDir != "" || codexErr == nil {
		t.Fatalf("clear %v, folder after %q, folder on a codex row refused: %v", saveErr, cleared[0].ConfigDir, codexErr == nil)
	}
}

// Feature: AI Provider 儲存
//
//	Scenario: 新增一筆 claude-code Provider 後再刪掉（claude-account-dir: Owner adds and removes Claude Providers）
//	  Given 已儲存設定
//	  When 儲存多一筆 id 7 帶帳號資料夾的 claude-code Provider，再存回沒有它的設定
//	  Then 先多一列並保留資料夾，之後那一列被刪掉，其餘 Provider 不動
//
// spectra-scenario: setup-wizard / Owner adds and removes Claude Providers
func Test_SettingsRepository_Save_Providers_AddAndRemoveOne(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	before := storedProviders(t, repository)
	folder := t.TempDir()
	withWork := config
	withWork.Providers = append(append([]settingsdomain.ProviderConfig{}, config.Providers...), settingsdomain.ProviderConfig{ID: 7, Kind: settingsdomain.ProfileClaudeCode, Name: "Claude（工作）", ConfigDir: folder})

	if err := repository.Save(ctx, withWork); err != nil {
		t.Fatal(err)
	}
	added, err := repository.Providers(ctx)
	if err != nil || len(added) != len(before)+1 || added[len(added)-1].ID != 7 || added[len(added)-1].ConfigDir != folder {
		t.Fatalf("after adding: %+v %v", added, err)
	}

	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	if after := storedProviders(t, repository); !reflect.DeepEqual(after, before) {
		t.Fatalf("after removing: %v, want %v", after, before)
	}
}
