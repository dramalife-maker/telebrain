package repository

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	settingsdomain "telebrain/domain/settings"

	"pkg/rdbms"

	"gorm.io/gorm"
)

func settingRowText(ctx context.Context, t *testing.T, db *gorm.DB, key string) string {
	t.Helper()
	var values []string
	if err := db.WithContext(ctx).Raw("SELECT value FROM app_settings WHERE key = ?", key).Scan(&values).Error; err != nil {
		t.Fatal(err)
	}
	if len(values) == 0 {
		return "<none>"
	}
	return values[0]
}

func execSettingSQL(ctx context.Context, t *testing.T, db *gorm.DB, statement string, arguments ...any) {
	t.Helper()
	if err := db.WithContext(ctx).Exec(statement, arguments...).Error; err != nil {
		t.Fatalf("%s: %v", statement, err)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 只有狀態旗標的列不算已存設定（settings-sqlite-store: State rows alone do not count as saved settings）
//	  Given 只有 state.inbox_user_client_configured 一列的資料庫
//	  When 載入設定
//	  Then 結果是 Empty
//
// spectra-scenario: settings-sqlite-store / State rows alone do not count as saved settings
func Test_SettingsRepository_Load_StateRowsAloneAreEmpty(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	execSettingSQL(ctx, t, repository.db, `INSERT INTO app_settings (key, value, updated_at) VALUES ('state.inbox_user_client_configured', 'true', '2026-12-02 09:00:00+08:00')`)

	result, err := repository.Load(ctx)

	if err != nil || result.State != settingsdomain.LoadStateEmpty {
		t.Fatalf("Load = %+v, %v", result, err)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 缺列的 key 讀成預設值（settings-sqlite-store: Missing key reads its default）
//	  Given 已存的設定，輪詢間隔那一列被刪掉
//	  When 載入設定
//	  Then 輪詢間隔是 30，其他設定不變
//
// spectra-scenario: settings-sqlite-store / Missing key reads its default
func Test_SettingsRepository_Load_MissingKeyReadsItsDefault(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Scheduler.PollIntervalSeconds = 99
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	execSettingSQL(ctx, t, repository.db, `DELETE FROM app_settings WHERE key = 'scheduler.poll_interval_seconds'`)

	result, err := repository.Load(ctx)

	if err != nil || result.State != settingsdomain.LoadStateLoaded || result.Config.Scheduler.PollIntervalSeconds != 30 || result.Config.MCP.Port != 9100 {
		t.Fatalf("Load = %+v, %v", result, err)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 壞掉的儲存值回 Invalid，原因只有 key 名，不帶值（settings-sqlite-store: Corrupt stored value）
//	  Given 已存的設定，mcp.port 那一列被改成 JSON 字串 "abc"、機密列被改成壞值
//	  When 載入設定
//	  Then 結果是 Invalid，原因提到 mcp.port；改壞機密列時原因提到那個 key 但不含值
//
// spectra-scenario: settings-sqlite-store / Corrupt stored value
func Test_SettingsRepository_Load_CorruptValueIsInvalidWithoutTheValue(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	if err := repository.Save(ctx, buildStoredConfig()); err != nil {
		t.Fatal(err)
	}
	execSettingSQL(ctx, t, repository.db, `UPDATE app_settings SET value = '"abc"' WHERE key = 'mcp.port'`)
	port, portErr := repository.Load(ctx)
	execSettingSQL(ctx, t, repository.db, `UPDATE app_settings SET value = '"9100"' WHERE key = 'mcp.port'`)
	execSettingSQL(ctx, t, repository.db, `UPDATE app_settings SET value = '["TOP-SECRET-VALUE"]' WHERE key = 'mcp.token'`)

	secret, secretErr := repository.Load(ctx)

	if portErr != nil || secretErr != nil || port.State != settingsdomain.LoadStateInvalid || !strings.Contains(port.Reason, "mcp.port") || strings.Contains(port.Reason, "abc") {
		t.Fatalf("port: %+v, %v", port, portErr)
	}
	if secret.State != settingsdomain.LoadStateInvalid || strings.Contains(secret.Reason, "TOP-SECRET-VALUE") {
		t.Fatalf("secret: %+v, %v", secret, secretErr)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 沒有人宣告的列被忽略並記一次警告，存檔不動它（settings-sqlite-store: Unknown stored key）
//	  Given 已存的設定，加上 future.option 這一列
//	  When 載入兩次、再存檔
//	  Then 設定照常載入；警告只有一行，帶 key 名、不帶值；存檔後那一列還在
//
// spectra-scenario: settings-sqlite-store / Unknown stored key
func Test_SettingsRepository_Load_IgnoresUnknownKeysWithOneWarning(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	execSettingSQL(ctx, t, repository.db, `INSERT INTO app_settings (key, value, updated_at) VALUES ('future.option', '"SOME-VALUE"', '2026-12-02 09:00:00+08:00')`)
	logged := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(previous)

	first, firstErr := repository.Load(ctx)
	_, secondErr := repository.Load(ctx)
	saveErr := repository.Save(ctx, config)

	if firstErr != nil || secondErr != nil || saveErr != nil || first.State != settingsdomain.LoadStateLoaded {
		t.Fatalf("load %+v %v, second %v, save %v", first, firstErr, secondErr, saveErr)
	}
	if lines := strings.Count(logged.String(), "future.option"); lines != 1 || strings.Contains(logged.String(), "SOME-VALUE") {
		t.Fatalf("warnings: %q", logged.String())
	}
	if text := settingRowText(ctx, t, repository.db, "future.option"); text != `"SOME-VALUE"` {
		t.Fatalf("the unknown row is %s", text)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 存檔只寫有變的 key，updated_at 只在變動時更新（settings-sqlite-store: Saving one changed value）
//	  Given 已存的設定，所有列的 updated_at 改成固定的舊時間
//	  When 只改心跳間隔後存檔
//	  Then 只有 heartbeat.interval_minutes 那一列的值與 updated_at 變了
//
// spectra-scenario: settings-sqlite-store / Saving one changed value
func Test_SettingsRepository_Save_WritesOnlyTheChangedKey(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	execSettingSQL(ctx, t, repository.db, `UPDATE app_settings SET updated_at = '2000-01-01 00:00:00+08:00'`)
	config.Heartbeat.IntervalMinutes = 45

	err := repository.Save(ctx, config)

	var touched []string
	if scanErr := repository.db.WithContext(ctx).Raw(`SELECT key FROM app_settings WHERE updated_at != '2000-01-01 00:00:00+08:00' ORDER BY key`).Scan(&touched).Error; scanErr != nil {
		t.Fatal(scanErr)
	}
	if err != nil || !slices.Equal(touched, []string{"heartbeat.interval_minutes"}) || settingRowText(ctx, t, repository.db, "heartbeat.interval_minutes") != "45" {
		t.Fatalf("err %v, rows written %v", err, touched)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 設定頁存檔不寫任何狀態旗標（settings-sqlite-store: Settings save keeps state flags）
//	  Given 兩個狀態旗標都是 true 的資料庫
//	  When 以 inbox.user_client_configured 為 false 存檔，再以 true 存檔到另一個全新的資料庫
//	  Then 前者兩個旗標仍是 true；後者沒有 state. 的列
//
// spectra-scenario: settings-sqlite-store / Settings save keeps state flags
func Test_SettingsRepository_Save_NeverWritesStateFlags(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}
	if err := repository.SaveUserClientLogin(ctx, 12345, "hash"); err != nil {
		t.Fatal(err)
	}
	if err := NewDismissalRepository(repository.db).Dismiss(ctx); err != nil {
		t.Fatal(err)
	}
	config.Inbox.UserClientConfigured = false

	err := repository.Save(ctx, config)

	dismissed, _ := NewDismissalRepository(repository.db).Dismissed(ctx)
	loaded, _ := repository.Load(ctx)
	if err != nil || !dismissed || !loaded.Config.Inbox.UserClientConfigured {
		t.Fatalf("err %v, dismissed %v, configured %v", err, dismissed, loaded.Config.Inbox.UserClientConfigured)
	}

	freshCtx, fresh := newTemporaryRepository(t)
	config.Inbox.UserClientConfigured = true
	if err := fresh.Save(freshCtx, config); err != nil {
		t.Fatal(err)
	}
	var stateRows []string
	if err := fresh.db.WithContext(freshCtx).Raw(`SELECT key FROM app_settings WHERE key LIKE 'state.%'`).Scan(&stateRows).Error; err != nil || len(stateRows) != 0 {
		t.Fatalf("state rows after a save: %v %v", stateRows, err)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 一次存檔一次 settings 事件；值相同的存檔不寫 app_settings，空值刪列（settings-sqlite-store: Settings saves write only changed keys and never state flags）
//	  Given 記下每次提交寫入資料表的觀察者
//	  When 存檔、再存同樣的設定、再把簡報清掉後存檔
//	  Then 第一次存檔只有一次提交通知且含 app_settings；第二次的通知不含 app_settings；第三次簡報那一列被刪掉
func Test_SettingsRepository_Save_ReportsOnceAndSkipsUnchangedRows(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	var reports [][]string
	if err := rdbms.Observe(repository.db, func(tables []string) { reports = append(reports, slices.Clone(tables)) }); err != nil {
		t.Fatal(err)
	}
	config := buildStoredConfig()

	firstErr := repository.Save(ctx, config)
	first := len(reports)
	secondErr := repository.Save(ctx, config)
	config.Brain.Briefing = nil
	thirdErr := repository.Save(ctx, config)

	if firstErr != nil || secondErr != nil || thirdErr != nil || first != 1 || !slices.Contains(reports[0], "app_settings") {
		t.Fatalf("errors %v %v %v, reports %v", firstErr, secondErr, thirdErr, reports)
	}
	if slices.Contains(reports[1], "app_settings") {
		t.Fatalf("a save with the same values wrote app_settings: %v", reports[1])
	}
	if text := settingRowText(ctx, t, repository.db, "brain.briefing"); text != "<none>" {
		t.Fatalf("brain.briefing is %s", text)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 登入寫入憑證與已設定旗標，停用只清旗標（settings-sqlite-store: Settings saves write only changed keys and never state flags）
//	  Given 已存的設定
//	  When 登入成功寫入、再停用
//	  Then 登入後載入的設定帶 API id、hash 與 configured=true；停用後 configured=false，API id 與 hash 還在；hash 是遮罩保留值時拒絕
func Test_SettingsRepository_UserClientLoginAndDisable(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	config.Inbox.UserClientAPIID, config.Inbox.UserClientAPIHash = nil, ""
	if err := repository.Save(ctx, config); err != nil {
		t.Fatal(err)
	}

	loginErr := repository.SaveUserClientLogin(ctx, 12345, "hash-abc")
	loggedIn, _ := repository.Load(ctx)
	disableErr := repository.DisableUserClient(ctx)
	disabled, _ := repository.Load(ctx)
	maskErr := repository.SaveUserClientLogin(ctx, 1, settingsdomain.SecretMask)

	inbox := loggedIn.Config.Inbox
	if loginErr != nil || disableErr != nil || !inbox.UserClientConfigured || inbox.UserClientAPIID == nil || *inbox.UserClientAPIID != 12345 || inbox.UserClientAPIHash != "hash-abc" {
		t.Fatalf("login %v, disable %v, inbox %+v", loginErr, disableErr, inbox)
	}
	after := disabled.Config.Inbox
	if after.UserClientConfigured || after.UserClientAPIID == nil || *after.UserClientAPIID != 12345 || after.UserClientAPIHash != "hash-abc" || maskErr == nil {
		t.Fatalf("disabled inbox %+v, mask error %v", after, maskErr)
	}
}

// Feature: 設定的 key-value 儲存
//
//	Scenario: 設定值裡的引號與 SQL 字元原樣存回（settings-sqlite-store: Application settings are stored as key-value rows）
//	  Given token 與簡報帶引號、分號與註解符號
//	  When 存檔再載入
//	  Then 讀回的值與存的一樣，資料表仍在
func Test_SettingsRepository_Save_StoresSQLCharactersAsValues(t *testing.T) {
	ctx, repository := newTemporaryRepository(t)
	config := buildStoredConfig()
	briefing := `x'; DROP TABLE app_settings; --`
	config.Chat.Token, config.Brain.Briefing = `1:"q"'; --`, &briefing

	err := repository.Save(ctx, config)

	loaded, loadErr := repository.Load(ctx)
	if err != nil || loadErr != nil || loaded.Config.Chat.Token != config.Chat.Token || loaded.Config.Brain.Briefing == nil || *loaded.Config.Brain.Briefing != briefing {
		t.Fatalf("err %v, load %v, loaded %+v", err, loadErr, loaded.Config.Chat.Token)
	}
}
