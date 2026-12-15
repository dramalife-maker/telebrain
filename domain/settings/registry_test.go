package settings

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// settingKeys are the keys of the design table, in the order the registry lists them.
var settingKeys = []string{
	"chat.token", "chat.group_id", "chat.admin_id", "chat.home_thread_id", "mcp.host", "mcp.port", "mcp.token",
	"brain.agent", "brain.model", "brain.effort", "brain.briefing", "brain.operator_salutation", "brain.display_name",
	"brain.session_reset_after_hours", "brain.doc_download_retention_hours", "scheduler.poll_interval_seconds",
	"scheduler.max_lateness_minutes", "inbox.digest_times", "inbox.raw_retention_days", "inbox.summary_retention_days",
	"inbox.processed_retention_days", "heartbeat.enabled", "heartbeat.interval_minutes", "heartbeat.active_hours",
	"heartbeat.check_due", "heartbeat.check_inbox", "heartbeat.check_stuck", "heartbeat.check_briefing",
	"inbox.user_client_api_id", "inbox.user_client_api_hash", "inbox.advice_enabled", "inbox.show_tab", "inbox.owner_aliases", "inbox.analysis_agent", "features.todo_sync", "features.advice_auto_ask", "features.habit_learning", "features.coworker_bot", "miniapp.enabled", "miniapp.port", "miniapp.public_url",
	"mcp_gateway.enabled", "mcp_gateway.port", "mcp_gateway.allowed_hosts",
	"state.inbox_user_client_configured", "state.onboarding_checklist_dismissed", "state.schedule_interest_feed_seeded", "state.update_auto_check", "state.update_skipped_version", "state.habit_last_run_date",
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 註冊表恰好是設計對照表的 key，key 名稱是小寫，只有 state. 開頭的是狀態旗標（settings-sqlite-store: Application settings are stored as key-value rows）
//	  Given 註冊表
//	  When 列出所有 key
//	  Then 與對照表的 key 與順序相同；每個 key 是小寫；狀態旗標與更新偏好恰好是六個 state. key；查不到的 key 不在表內
func Test_Registry_ListsTheDesignTable(t *testing.T) {
	var keys, stateKeys []string
	for _, setting := range Settings() {
		keys = append(keys, setting.Key)
		if setting.State {
			stateKeys = append(stateKeys, setting.Key)
		}
		if setting.Key != strings.ToLower(setting.Key) || setting.State != strings.HasPrefix(setting.Key, StatePrefix) {
			t.Errorf("key %q: state %v", setting.Key, setting.State)
		}
	}
	_, isKnown := LookupSetting("future.option")

	if !slices.Equal(keys, settingKeys) || !slices.Equal(stateKeys, []string{KeyUserClientConfigured, KeyOnboardingDismissed, KeyInterestFeedSeeded, KeyUpdateAutoCheck, KeyUpdateSkippedVersion, KeyHabitLastRunDate}) || isKnown {
		t.Fatalf("keys %v, state %v, future.option known %v", keys, stateKeys, isKnown)
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 每個 key 的預設值就是首次設定範本的值，缺列時讀到預設（settings-sqlite-store: Missing key reads its default）
//	  Given 沒有任何列
//	  When 套用空的列集合
//	  Then 各分組的值與 NewFirstRunConfig 相同
//
// spectra-scenario: settings-sqlite-store / Missing key reads its default
// spectra-scenario: todo-sync-feature-toggle / Default is off
// spectra-scenario: settings-web-ui / Default shows the tab
// spectra-scenario: telegram-mini-app / Disabled by default
func Test_Registry_DefaultsMatchTheFirstRunTemplate(t *testing.T) {
	var config Config

	unknown, err := config.ApplyRows(map[string]string{})

	template := NewFirstRunConfig()
	if err != nil || len(unknown) != 0 {
		t.Fatalf("err %v, unknown %v", err, unknown)
	}
	for name, pair := range map[string][2]any{
		"chat": {config.Chat.Token + "|" + string(rune(config.Chat.GroupID)), template.Chat.Token + "|" + string(rune(template.Chat.GroupID))},
		"mcp":  {config.MCP, template.MCP}, "brain": {config.Brain, template.Brain}, "scheduler": {config.Scheduler, template.Scheduler},
		"inbox": {config.Inbox, template.Inbox}, "heartbeat": {config.Heartbeat, HeartbeatConfig{IntervalMinutes: 30, CheckBriefing: true}},
		"features": {config.Features, FeaturesConfig{}}, "miniapp": {config.MiniApp, template.MiniApp},
	} {
		got, want := pair[0], pair[1]
		if name == "inbox" {
			// the whitelists are no key; the rest of the template inbox must match
			got, want = config.Inbox.AdviceEnabled, template.Inbox.AdviceEnabled
			if !config.Inbox.ShowTab || !template.Inbox.ShowTab {
				t.Errorf("show tab = %v, template %v, want both on", config.Inbox.ShowTab, template.Inbox.ShowTab)
			}
			if !slices.Equal(config.Inbox.DigestTimes, template.Inbox.DigestTimes) || config.Inbox.RawRetentionDays != template.Inbox.RawRetentionDays ||
				config.Inbox.SummaryRetentionDays != template.Inbox.SummaryRetentionDays || config.Inbox.ProcessedRetentionDays != template.Inbox.ProcessedRetentionDays {
				t.Errorf("inbox = %+v, template %+v", config.Inbox, template.Inbox)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %+v, template %+v", name, got, want)
		}
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 寫出的列讀回來是同一份設定（settings-sqlite-store: Application settings are stored as key-value rows）
//	  Given 每個欄位都不是預設值的設定（含機密、可為空的欄位與摘要時間）
//	  When 寫成列再讀回
//	  Then 讀回的欄位與原本相同；狀態旗標不在列內
func Test_Registry_RowsRoundTripAConfig(t *testing.T) {
	homeThread, apiID := int64(77), int32(12345)
	model, effort, briefing, salutation, hours := "opus", "high", "工作指示", "主人", "08:00-22:00"
	original := NewFirstRunConfig()
	original.Chat.Token, original.Chat.GroupID, original.Chat.AdminID, original.Chat.HomeThreadID = "123456:TOKEN", -1001, 42, &homeThread
	original.MCP.Host, original.MCP.Port, original.MCP.Token = "localhost", 9100, "mcp-secret"
	original.Brain.Agent, original.Brain.Model, original.Brain.Effort, original.Brain.Briefing, original.Brain.OperatorSalutation = "codex", &model, &effort, &briefing, &salutation
	original.Brain.SessionResetAfterHours, original.Brain.DocDownloadRetentionHours = 12, 0
	original.Brain.DisplayName = "小美"
	original.Scheduler.PollIntervalSeconds, original.Scheduler.MaxLatenessMinutes = 45, 5
	original.Inbox.DigestTimes, original.Inbox.RawRetentionDays, original.Inbox.SummaryRetentionDays, original.Inbox.ProcessedRetentionDays = []string{"09:00"}, 0, 90, 1
	original.Inbox.UserClientAPIID, original.Inbox.UserClientAPIHash, original.Inbox.AdviceEnabled = &apiID, "hash", true
	original.Inbox.UserClientConfigured = true
	original.Features.TodoSync, original.Features.AdviceAutoAsk = true, true
	original.Features.HabitLearning = true
	original.Features.CoworkerBot = true
	original.MiniApp = MiniAppConfig{Enabled: true, Port: 9200, PublicURL: "https://tb.example.com/app"}
	original.Inbox.ShowTab = false
	original.Inbox.OwnerAliases = []string{"Power", "老大"}
	original.Heartbeat.Enabled, original.Heartbeat.IntervalMinutes, original.Heartbeat.ActiveHours = true, 15, &hours
	original.Heartbeat.CheckDue, original.Heartbeat.CheckInbox, original.Heartbeat.CheckStuck, original.Heartbeat.CheckBriefing = false, true, true, false

	rows, err := original.SettingRows()
	stored := map[string]string{}
	for _, row := range rows {
		stored[row.Key] = row.Text
	}
	var loaded Config
	_, applyErr := loaded.ApplyRows(stored)

	if err != nil || applyErr != nil {
		t.Fatalf("encode %v, apply %v", err, applyErr)
	}
	original.Inbox.UserClientConfigured = false
	loaded.Chat.Allowed, loaded.Inbox.DMWhitelist, loaded.Inbox.GroupWhitelist = original.Chat.Allowed, original.Inbox.DMWhitelist, original.Inbox.GroupWhitelist
	loaded.Providers, loaded.Agents, loaded.Chat.Platform = original.Providers, original.Agents, original.Chat.Platform
	if !reflect.DeepEqual(loaded, original) {
		t.Fatalf("loaded %+v\noriginal %+v", loaded, original)
	}
	for key := range stored {
		if strings.HasPrefix(key, StatePrefix) {
			t.Errorf("a settings save wrote the state key %s", key)
		}
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 空值不存列：空白與 nil 的文字、空的機密、nil 的數字；非空的值即使等於預設也存（settings-sqlite-store: Settings saves write only changed keys and never state flags）
//	  Given token、主機、模型、簡報、時段、API id 都是空白或 nil 的設定，以及全部等於預設的欄位
//	  When 取出要寫的列
//	  Then 空白與 nil 的 key 沒有列；數字與非空的值有列，值等於預設也有
func Test_Registry_EmptyValuesHaveNoRow(t *testing.T) {
	blank := "  "
	config := NewFirstRunConfig()
	config.MCP.Host, config.Brain.Briefing, config.Brain.Model, config.Heartbeat.ActiveHours = " ", &blank, &blank, &blank

	rows, err := config.SettingRows()

	keys := map[string]string{}
	for _, row := range rows {
		keys[row.Key] = row.Text
	}
	for _, key := range []string{"chat.token", "mcp.token", "mcp.host", "brain.model", "brain.effort", "brain.briefing", "brain.operator_salutation", "heartbeat.active_hours", "inbox.user_client_api_id", "inbox.user_client_api_hash", "chat.home_thread_id"} {
		if _, isStored := keys[key]; isStored {
			t.Errorf("%s has a row: %s", key, keys[key])
		}
	}
	for key, want := range map[string]string{"mcp.port": "8765", "chat.group_id": "0", "brain.agent": `"claude-code"`, "brain.display_name": `"助理"`, "heartbeat.enabled": "true", "heartbeat.check_due": "true", "heartbeat.check_stuck": "false", "inbox.digest_times": `["12:30","20:00"]`, "miniapp.enabled": "false", "miniapp.port": "8767"} {
		if keys[key] != want {
			t.Errorf("%s = %q, want %q", key, keys[key], want)
		}
	}
	if err != nil || len(rows) != 29 || keys["features.advice_auto_ask"] != "false" || keys["features.habit_learning"] != "false" || keys["features.coworker_bot"] != "false" {
		t.Fatalf("err %v, %d rows: %v", err, len(rows), keys)
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 讀到型別不符或超出範圍的值時回錯誤，錯誤只寫 key 名，不帶值（settings-sqlite-store: Corrupt stored value）
//	  Given 各種壞掉的儲存值，其中含機密 key 的壞值
//	  When 套用
//	  Then 都回 *SettingError，指向該 key；錯誤文字不含儲存值
//
// spectra-scenario: settings-sqlite-store / Corrupt stored value
func Test_Registry_RejectsCorruptStoredValues_Table(t *testing.T) {
	tests := []struct {
		key, text string
	}{
		{"mcp.port", `"abc"`}, {"mcp.port", `0`}, {"mcp.port", `65536`}, {"mcp.port", `8765.5`}, {"mcp.port", `1e3`}, {"mcp.port", `null`},
		{"brain.session_reset_after_hours", `0`}, {"scheduler.poll_interval_seconds", `-1`}, {"inbox.raw_retention_days", `-1`},
		{"heartbeat.interval_minutes", `0`}, {"heartbeat.enabled", `"true"`}, {"heartbeat.enabled", `1`}, {"inbox.advice_enabled", `null`},
		{"chat.token", `42`}, {"chat.token", `null`}, {"mcp.token", `["SECRET-VALUE"]`}, {"inbox.user_client_api_hash", `{"x":"SECRET-VALUE"}`},
		{"brain.agent", `5`}, {"brain.model", `7`}, {"heartbeat.active_hours", `"25:00-26:00"`}, {"heartbeat.active_hours", `"nonsense"`},
		{"brain.briefing", `"` + strings.Repeat("字", BriefingMaxBytes) + `"`},
		{"inbox.digest_times", `"12:30"`}, {"inbox.digest_times", `null`}, {"inbox.digest_times", `[1,2]`},
		{"inbox.user_client_api_id", `0`}, {"inbox.user_client_api_id", `2147483648`}, {"inbox.user_client_api_id", `"7"`},
		{"state.inbox_user_client_configured", `1`}, {"state.onboarding_checklist_dismissed", `"yes"`}, {"chat.group_id", `1.5`}, {"chat.home_thread_id", `"x"`},
	}
	for _, testCase := range tests {
		t.Run(testCase.key+" "+testCase.text[:min(len(testCase.text), 20)], func(t *testing.T) {
			var config Config

			_, err := config.ApplyRows(map[string]string{testCase.key: testCase.text})

			var settingErr *SettingError
			if !errors.As(err, &settingErr) || settingErr.Key != testCase.key || strings.Contains(err.Error(), "SECRET-VALUE") {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 合法的邊界值被接受；未知的列被忽略並回報（settings-sqlite-store: Unknown stored key）
//	  Given 邊界值與一個沒有人宣告的 key
//	  When 套用
//	  Then 邊界值讀進欄位；未知 key 列在 unknown，其他照常讀入
//
// spectra-scenario: settings-sqlite-store / Unknown stored key
func Test_Registry_AcceptsBoundariesAndReportsUnknownKeys(t *testing.T) {
	var config Config

	unknown, err := config.ApplyRows(map[string]string{
		"mcp.port": "1", "inbox.raw_retention_days": "0", "heartbeat.interval_minutes": "1", "inbox.user_client_api_id": "2147483647",
		"chat.home_thread_id": "null", "inbox.digest_times": "[]", "future.option": `"x"`, "another.future": "1",
	})

	if err != nil || !slices.Equal(unknown, []string{"another.future", "future.option"}) {
		t.Fatalf("err %v, unknown %v", err, unknown)
	}
	if config.MCP.Port != 1 || config.Inbox.RawRetentionDays != 0 || config.Heartbeat.IntervalMinutes != 1 || config.Inbox.UserClientAPIID == nil || *config.Inbox.UserClientAPIID != 2147483647 ||
		config.Chat.HomeThreadID != nil || !slices.Equal(config.Inbox.DigestTimes, []string{"12:30", "20:00"}) {
		t.Fatalf("config = %+v", config)
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 不合法的值寫不進去：超出範圍、過長的簡報、壞的時段，以及任一機密 key 的值是 __KEEP__
//	  Given 各種不合法的設定
//	  When 取出要寫的列
//	  Then 都回 *SettingError 指向該 key；機密的錯誤不含值
func Test_Registry_RefusesInvalidValuesAndTheKeepMask_Table(t *testing.T) {
	tooLong, badHours := strings.Repeat("a", BriefingMaxBytes+1), "late"
	zeroID := int32(0)
	tests := []struct {
		key    string
		change func(*Config)
	}{
		{"mcp.port", func(config *Config) { config.MCP.Port = 0 }},
		{"brain.session_reset_after_hours", func(config *Config) { config.Brain.SessionResetAfterHours = 0 }},
		{"scheduler.max_lateness_minutes", func(config *Config) { config.Scheduler.MaxLatenessMinutes = 0 }},
		{"heartbeat.interval_minutes", func(config *Config) { config.Heartbeat.IntervalMinutes = 0 }},
		{"brain.briefing", func(config *Config) { config.Brain.Briefing = &tooLong }},
		{"heartbeat.active_hours", func(config *Config) { config.Heartbeat.ActiveHours = &badHours }},
		{"inbox.user_client_api_id", func(config *Config) { config.Inbox.UserClientAPIID = &zeroID }},
		{"chat.token", func(config *Config) { config.Chat.Token = SecretMask }},
		{"mcp.token", func(config *Config) { config.MCP.Token = SecretMask }},
		{"inbox.user_client_api_hash", func(config *Config) { config.Inbox.UserClientAPIHash = SecretMask }},
	}
	for _, testCase := range tests {
		t.Run(testCase.key, func(t *testing.T) {
			config := NewFirstRunConfig()
			testCase.change(&config)

			_, err := config.SettingRows()

			var settingErr *SettingError
			if !errors.As(err, &settingErr) || settingErr.Key != testCase.key {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

// Feature: 設定 key 的註冊表
//
//	Scenario: 註冊表標為機密的 key，正是 Config.Masked() 遮罩的欄位
//	  Given 三個機密都有值的設定
//	  When 遮罩後逐 key 取出儲存文字
//	  Then 文字是遮罩保留值的恰好是標為機密的 key
func Test_Registry_SecretKeysAreTheMaskedFields(t *testing.T) {
	config := NewFirstRunConfig()
	config.Chat.Token, config.MCP.Token, config.Inbox.UserClientAPIHash = "chat-token", "mcp-token", "api-hash"

	masked := config.Masked()

	var secrets, maskedKeys []string
	for _, setting := range Settings() {
		text, isStored, err := setting.Encode(masked)
		if err != nil {
			t.Fatal(err)
		}
		if setting.Secret {
			secrets = append(secrets, setting.Key)
		}
		if isStored && text == quoted(SecretMask) {
			maskedKeys = append(maskedKeys, setting.Key)
		}
	}
	if !slices.Equal(secrets, maskedKeys) || !slices.Equal(secrets, []string{"chat.token", "mcp.token", "inbox.user_client_api_hash"}) {
		t.Fatalf("secret keys %v, masked keys %v", secrets, maskedKeys)
	}
}

// Feature: 心跳預設檢查設定
//
//	Scenario: 新安裝的範本心跳開啟、時段 08:00-21:00、只有前兩項檢查開；既有安裝已存的開關與時段不變，沒有的四個檢查讀成 false
//	  Given 首次設定範本；以及只有舊三個 heartbeat 列（停用、60 分鐘、20:00-23:00）的資料庫列
//	  When 讀範本、套用舊列
//	  Then 範本為 enabled、08:00-21:00、check_due 與 check_inbox 為 true、其餘 false；舊列讀回的開關與時段照舊，四個檢查都是 false
//
// spectra-scenario: heartbeat / Existing installation is not switched on
func Test_Heartbeat_NewInstallDefaultsAndExistingRows(t *testing.T) {
	template := NewFirstRunConfig().Heartbeat
	var existing Config

	_, err := existing.ApplyRows(map[string]string{"heartbeat.enabled": "false", "heartbeat.interval_minutes": "60", "heartbeat.active_hours": `"20:00-23:00"`})

	if template.ActiveHours == nil || *template.ActiveHours != "08:00-21:00" || !template.Enabled || !template.CheckDue || !template.CheckInbox || template.CheckStuck || !template.CheckBriefing {
		t.Fatalf("first run heartbeat %+v", template)
	}
	heartbeat := existing.Heartbeat
	if err != nil || heartbeat.Enabled || heartbeat.IntervalMinutes != 60 || heartbeat.ActiveHours == nil || *heartbeat.ActiveHours != "20:00-23:00" ||
		heartbeat.CheckDue || heartbeat.CheckInbox || heartbeat.CheckStuck || !heartbeat.CheckBriefing {
		t.Fatalf("existing heartbeat %+v, err %v", heartbeat, err)
	}
}
