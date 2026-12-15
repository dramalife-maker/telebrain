package settings

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func buildValidConfig() Config {
	config := NewFirstRunConfig()
	config.Chat.Token = "123456:ABCDEFGH"
	config.Chat.Allowed = map[int64]ChatAccess{1001: {UserIDs: []int64{1001}}}
	config.Chat.GroupID = 1001
	config.Chat.AdminID = 1001
	config.MCP.Token = "mcp-token"
	return config
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 首次設定範本與 Rust 版相同（go-runtime-skeleton: Setup mode and settings API）
//	  Given 首次設定範本遮罩後序列化
//	  When 與 Rust 版 GET /settings/api/config 的 config 欄位比較
//	  Then JSON 內容相同
func Test_NewFirstRunConfig_MatchesRustTemplate_JSON(t *testing.T) {
	want, err := os.ReadFile("testdata/first_run_config.json")
	if err != nil {
		t.Fatal(err)
	}

	got, err := json.Marshal(NewFirstRunConfig().Masked())
	if err != nil {
		t.Fatal(err)
	}

	var gotValue, wantValue any
	if err := json.Unmarshal(got, &gotValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &wantValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("template JSON differs\n got: %s\nwant: %s", got, want)
	}
}

// buildConfigJSON returns a JSON object holding every required section; overrides replace sections.
func buildConfigJSON(t *testing.T, overrides map[string]any) string {
	t.Helper()
	sections := map[string]any{
		"chat":      map[string]any{"token": "", "allowed": map[string]any{}, "group_id": 0, "admin_id": 0},
		"mcp":       map[string]any{"token": ""},
		"brain":     map[string]any{},
		"providers": []any{},
		"agents":    map[string]any{},
	}
	for name, value := range overrides {
		sections[name] = value
	}
	encoded, err := json.Marshal(sections)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 解碼嚴格且可省略的欄位用預設值（go-runtime-skeleton: Settings save validation parity）
//	  Given 含必填欄位、其餘省略或帶錯的 JSON
//	  When 解碼成 Config
//	  Then 未知欄位與不合法的列舉被拒；省略的欄位取預設值
func Test_Config_UnmarshalJSON_StrictWithDefaults_Table(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
		raw       string
		wantError bool
		check     func(t *testing.T, config Config)
	}{
		{
			name:      "required sections only takes every default",
			overrides: nil,
			check: func(t *testing.T, config Config) {
				if config.MCP.Port != 8765 || config.Heartbeat.IntervalMinutes != 30 || config.Chat.Platform != "telegram" {
					t.Fatalf("defaults not applied: %+v", config)
				}
			},
		},
		{name: "unknown top-level field", overrides: map[string]any{"extra": 1}, wantError: true},
		{name: "unknown nested field", overrides: map[string]any{"mcp": map[string]any{"token": "", "extra": 1}}, wantError: true},
		{name: "port out of range", overrides: map[string]any{"mcp": map[string]any{"token": "", "port": 70000}}, wantError: true},
		{
			name: "chat ids as object keys",
			overrides: map[string]any{"chat": map[string]any{
				"token": "", "group_id": 0, "admin_id": 0,
				"allowed": map[string]any{"-100": map[string]any{"user_ids": []int64{1}, "thread_ids": []any{nil, 5}}},
			}},
			check: func(t *testing.T, config Config) {
				access := config.Chat.Allowed[-100]
				if len(access.ThreadIDs) != 2 || access.ThreadIDs[0] != nil || *access.ThreadIDs[1] != 5 {
					t.Fatalf("access = %+v", access)
				}
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var config Config
			err := json.Unmarshal([]byte(buildConfigJSON(t, testCase.overrides)), &config)

			if testCase.wantError {
				if err == nil {
					t.Fatalf("expected an error, got config %+v", config)
				}
				return
			}
			if err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			testCase.check(t, config)
		})
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 缺少必填欄位時回報第一個缺漏的欄位（go-runtime-skeleton: Settings save validation parity）
//	  Given 各區段缺少必填欄位的 JSON
//	  When 解碼成 Config
//	  Then 錯誤訊息為「missing field `欄位`」，欄位依宣告順序取第一個缺漏的
func Test_Config_UnmarshalJSON_ReportsMissingField_Table(t *testing.T) {
	tests := []struct {
		name  string
		raw   string
		field string
	}{
		{name: "no sections", raw: `{}`, field: "chat"},
		{name: "mcp missing", raw: `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0}}`, field: "mcp"},
		{name: "brain missing", raw: `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""}}`, field: "brain"},
		{name: "providers missing", raw: `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""},"brain":{}}`, field: "providers"},
		{name: "agents missing", raw: `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""},"brain":{},"providers":[]}`, field: "agents"},
		{name: "chat without fields", raw: `{"chat":{},"mcp":{},"brain":{},"providers":[],"agents":{}}`, field: "token"},
		{name: "chat without allowed", raw: `{"chat":{"token":"t"},"mcp":{},"brain":{},"agents":{}}`, field: "allowed"},
		{name: "chat without group id", raw: `{"chat":{"token":"t","allowed":{}},"mcp":{},"brain":{},"agents":{}}`, field: "group_id"},
		{name: "chat without admin id", raw: `{"chat":{"token":"t","allowed":{},"group_id":1},"mcp":{},"brain":{},"agents":{}}`, field: "admin_id"},
		{name: "mcp without token", raw: `{"chat":{"token":"t","allowed":{},"group_id":1,"admin_id":1},"mcp":{},"brain":{},"providers":[],"agents":{}}`, field: "token"},
		{name: "access without user ids", raw: `{"chat":{"token":"t","allowed":{"1":{}},"group_id":1,"admin_id":1},"mcp":{"token":"t"},"brain":{},"agents":{}}`, field: "user_ids"},
		{name: "whitelist entry without chat id", raw: `{"chat":{"token":"t","allowed":{},"group_id":1,"admin_id":1},"mcp":{"token":"t"},"brain":{},"agents":{},"inbox":{"dm_whitelist":[{}]}}`, field: "chat_id"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var config Config
			err := json.Unmarshal([]byte(testCase.raw), &config)

			want := "missing field `" + testCase.field + "`"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("error = %v, want %q", err, want)
			}
		})
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 未知欄位與不合法的列舉使用 Rust 版的錯誤訊息（go-runtime-skeleton: Settings save validation parity）
//	  Given 帶未知欄位或不合法列舉值的 JSON
//	  When 解碼成 Config
//	  Then 錯誤訊息與 Rust 版（serde）相同
func Test_Config_UnmarshalJSON_UsesRustErrorText_Table(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]any
		want      string
	}{
		{
			name:      "unknown top-level field",
			overrides: map[string]any{"surprise": 1},
			want:      "unknown field `surprise`, expected one of `chat`, `mcp`, `brain`, `scheduler`, `inbox`, `heartbeat`, `features`, `miniapp`, `mcp_gateway`, `providers`, `agents`",
		},
		{
			name:      "unknown mcp field",
			overrides: map[string]any{"mcp": map[string]any{"token": "", "surprise": 1}},
			want:      "unknown field `surprise`, expected one of `host`, `port`, `token`",
		},
		{
			name:      "unknown scheduler field",
			overrides: map[string]any{"scheduler": map[string]any{"surprise": 1}},
			want:      "unknown field `surprise`, expected `poll_interval_seconds` or `max_lateness_minutes`",
		},
		{
			name:      "the removed scheduler time zone",
			overrides: map[string]any{"scheduler": map[string]any{"timezone": "Asia/Taipei"}},
			want:      "unknown field `timezone`, expected `poll_interval_seconds` or `max_lateness_minutes`",
		},
		{
			name:      "invalid provider kind",
			overrides: map[string]any{"providers": []any{map[string]any{"id": 1, "kind": "nope", "name": "N"}}},
			want:      "unknown variant `nope`, expected one of `claude-code`, `cursor`, `agy`, `codex`",
		},
		{
			name:      "the removed todo destination",
			overrides: map[string]any{"inbox": map[string]any{"todo_destination": "mytodo"}},
			want:      "unknown field `todo_destination`, expected one of `digest_times`, `raw_retention_days`, `summary_retention_days`, `processed_retention_days`, `dm_whitelist`, `group_whitelist`, `user_client_configured`, `user_client_api_id`, `user_client_api_hash`, `advice_enabled`, `show_tab`, `owner_aliases`, `analysis_agent`",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var config Config
			err := json.Unmarshal([]byte(buildConfigJSON(t, testCase.overrides)), &config)

			if err == nil || err.Error() != testCase.want {
				t.Fatalf("error = %v, want %q", err, testCase.want)
			}
		})
	}
}

// Feature: 設定驗證
//
//	Scenario: 心跳間隔為 0 時 general 也回報（go-runtime-skeleton: Settings save validation parity）
//	  Given 心跳間隔為 0 的設定
//	  When 呼叫 ValidateForSave
//	  Then 先有 heartbeat.interval_minutes，最後有 general 且訊息與 Rust 版相同
func Test_Config_ValidateForSave_ReportsHeartbeatIntervalInGeneral(t *testing.T) {
	config := buildValidConfig()
	config.Heartbeat.IntervalMinutes = 0

	errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

	want := []FieldError{
		{Field: "heartbeat.interval_minutes", Message: "interval_minutes 不得小於 1"},
		{Field: "general", Message: "heartbeat.interval_minutes 不得小於 1"},
	}
	if !reflect.DeepEqual(errors, want) {
		t.Fatalf("errors = %+v, want %+v", errors, want)
	}
}

// Feature: 設定秘密欄位
//
//	Scenario: 遮罩、保留與提示（go-runtime-skeleton: Setup mode and settings API）
//	  Given 含 token 的設定
//	  When 遮罩後再以 KeepMaskedSecrets 還原
//	  Then 回傳值不含明文；遮罩值還原成原值；提示只在長度至少 8 字元時給末四碼
func Test_Config_MaskedAndKeep_SecretsRoundtrip(t *testing.T) {
	original := buildValidConfig()
	original.Inbox.UserClientAPIHash = "hash-1234567"

	masked := original.Masked()

	if masked.Chat.Token != SecretMask || masked.MCP.Token != SecretMask || masked.Inbox.UserClientAPIHash != SecretMask {
		t.Fatalf("secrets not masked: %+v", masked)
	}
	if original.Chat.Token == SecretMask {
		t.Fatal("Masked changed the receiver")
	}
	masked.KeepMaskedSecrets(original)
	if masked.Chat.Token != original.Chat.Token || masked.MCP.Token != original.MCP.Token {
		t.Fatalf("secrets not restored: %+v", masked)
	}
	hints := original.SecretHints()
	if hints["chat.token"] == nil || *hints["chat.token"] != "EFGH" || hints["inbox.user_client_api_hash"] == nil {
		t.Fatalf("hints = %v", hints)
	}
	if _, hasMCPToken := hints["mcp.token"]; hasMCPToken || len(hints) != 2 {
		t.Fatalf("hints must cover exactly the two secrets: %v", hints)
	}
}

// Feature: 設定驗證
//
//	Scenario: 儲存前逐欄位驗證（go-runtime-skeleton: Setup mode and settings API）
//	  Given 一份合法設定逐項改壞
//	  When 呼叫 ValidateForSave
//	  Then 回報對應欄位的錯誤；合法設定沒有錯誤
func Test_Config_ValidateForSave_ReportsFields_Table(t *testing.T) {
	alwaysAvailable := func(uint16) bool { return true }
	tests := []struct {
		name      string
		mutate    func(config *Config)
		wantField string
	}{
		{name: "valid", mutate: func(*Config) {}, wantField: ""},
		{name: "empty chat token", mutate: func(config *Config) { config.Chat.Token = " " }, wantField: "chat.token"},
		{name: "masked chat token", mutate: func(config *Config) { config.Chat.Token = SecretMask }, wantField: "chat.token"},
		{name: "empty mcp token", mutate: func(config *Config) { config.MCP.Token = "" }, wantField: "mcp.token"},
		{name: "mcp token with the run token prefix", mutate: func(config *Config) { config.MCP.Token = "telebrain-run-abc" }, wantField: "mcp.token"},
		{name: "mcp token with the run token prefix after spaces", mutate: func(config *Config) { config.MCP.Token = "  telebrain-run-abc" }, wantField: "mcp.token"},
		{name: "mcp token that only contains the prefix", mutate: func(config *Config) { config.MCP.Token = "my-telebrain-run-token" }, wantField: ""},
		{name: "zero mcp port", mutate: func(config *Config) { config.MCP.Port = 0 }, wantField: "mcp.port"},
		{name: "zero poll interval", mutate: func(config *Config) { config.Scheduler.PollIntervalSeconds = 0 }, wantField: "scheduler.poll_interval_seconds"},
		{name: "zero lateness", mutate: func(config *Config) { config.Scheduler.MaxLatenessMinutes = 0 }, wantField: "scheduler.max_lateness_minutes"},
		{name: "zero session reset", mutate: func(config *Config) { config.Brain.SessionResetAfterHours = 0 }, wantField: "brain.session_reset_after_hours"},
		{name: "zero heartbeat interval", mutate: func(config *Config) { config.Heartbeat.IntervalMinutes = 0 }, wantField: "heartbeat.interval_minutes"},
		{name: "bad active hours", mutate: func(config *Config) { bad := "25:00-26:00"; config.Heartbeat.ActiveHours = &bad }, wantField: "heartbeat.active_hours"},
		{name: "equal active hours", mutate: func(config *Config) { bad := "08:00-08:00"; config.Heartbeat.ActiveHours = &bad }, wantField: "heartbeat.active_hours"},
		{name: "no allowed chats", mutate: func(config *Config) { config.Chat.Allowed = map[int64]ChatAccess{} }, wantField: "general"},
		{name: "group not allowed", mutate: func(config *Config) { config.Chat.GroupID = 5 }, wantField: "general"},
		{name: "admin not allowed", mutate: func(config *Config) { config.Chat.AdminID = 5 }, wantField: "general"},
		{name: "empty user ids", mutate: func(config *Config) { config.Chat.Allowed[1001] = ChatAccess{} }, wantField: "general"},
		{name: "thread id 1", mutate: func(config *Config) {
			one := int64(1)
			config.Chat.Allowed[1001] = ChatAccess{UserIDs: []int64{1001}, ThreadIDs: []*int64{&one}}
		}, wantField: "general"},
		{name: "home thread 1", mutate: func(config *Config) { one := int64(1); config.Chat.HomeThreadID = &one }, wantField: "general"},
		{name: "brain agent missing", mutate: func(config *Config) { config.Brain.Agent = "ghost" }, wantField: "general"},
		{name: "brain agent disabled", mutate: func(config *Config) {
			agent := config.Agents["claude-code"]
			agent.Enabled = false
			config.Agents["claude-code"] = agent
		}, wantField: "general"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			config := buildValidConfig()
			testCase.mutate(&config)

			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: alwaysAvailable})

			if testCase.wantField == "" {
				if len(errors) != 0 {
					t.Fatalf("expected no errors, got %v", errors)
				}
				return
			}
			for _, fieldError := range errors {
				if fieldError.Field == testCase.wantField {
					return
				}
			}
			t.Fatalf("no error for %q in %v", testCase.wantField, errors)
		})
	}
}

// Feature: 設定驗證
//
//	Scenario: port 可用性
//	  Given 合法設定，目標 port 被佔用
//	  When 呼叫 ValidateForSave
//	  Then 回報 mcp.port；若該 port 正是本行程已綁定的 port 則不檢查
func Test_Config_ValidateForSave_ChecksPortAvailability(t *testing.T) {
	config := buildValidConfig()
	config.MCP.Port = 9000
	busy := func(uint16) bool { return false }

	errors := config.ValidateForSave(SaveOptions{IsPortAvailable: busy})
	if len(errors) != 1 || errors[0].Field != "mcp.port" || !strings.Contains(errors[0].Message, "127.0.0.1:9000") {
		t.Fatalf("errors = %v", errors)
	}

	bound := uint16(9000)
	if errors := config.ValidateForSave(SaveOptions{IsPortAvailable: busy, BoundPort: &bound}); len(errors) != 0 {
		t.Fatalf("bound port must be exempt, got %v", errors)
	}
}

// Feature: 預設 briefing
//
//	Scenario: 內建預設與 Rust 版相同
//	  When 讀取 DefaultBrainBriefing
//	  Then 含 {{operator}} 與 {{agents}} 佔位符
func Test_DefaultBrainBriefing_ContainsPlaceholders(t *testing.T) {
	briefing := DefaultBrainBriefing()

	if !strings.Contains(briefing, "{{operator}}") || !strings.Contains(briefing, "{{agents}}") {
		t.Fatalf("briefing lacks placeholders: %q", briefing)
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 已移除的收件匣待辦目的地欄位一律被當成未知欄位拒絕（remove-inbox-todo-destination: Confirmed inbox items are always written to mytodo）
//	  Given 帶 inbox.todo_destination、todo_mcp_name、todo_mcp_url、todo_mcp_token 或 todo_instruction 的 JSON
//	  When 解碼成 Config
//	  Then 每一個都回「unknown field」錯誤，點名該欄位
func Test_Config_UnmarshalJSON_RejectsTheRemovedTodoDestinationFields(t *testing.T) {
	for _, key := range []string{"todo_destination", "todo_mcp_name", "todo_mcp_url", "todo_mcp_token", "todo_instruction"} {
		t.Run(key, func(t *testing.T) {
			var config Config

			err := json.Unmarshal([]byte(buildConfigJSON(t, map[string]any{"inbox": map[string]any{key: "x"}})), &config)

			if err == nil || !strings.HasPrefix(err.Error(), "unknown field `"+key+"`") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

// Feature: model 與 effort 的輸入檢查
//
//	Scenario: 存設定時大腦與各 agent 的 model、effort 不合規定就指出欄位；讀取既有設定不受影響（go-agent-backends: Agent model and effort values are validated on input）
//	  Given 大腦與一個 agent 的 model、effort 各藏指令的設定
//	  When 儲存前驗證，以及檢查能否啟動
//	  Then 四個欄位各有一個錯誤，訊息不回顯該值；啟動檢查照舊通過
func Test_ValidateForSave_RefusesUnsafeModelValues(t *testing.T) {
	config := buildValidConfig()
	injected := "x&calc"
	var name string
	for candidate := range config.Agents {
		name = candidate
		break
	}
	row := config.Agents[name]
	row.Model, row.Effort = &injected, &injected
	config.Agents[name] = row
	config.Brain.Model, config.Brain.Effort = &injected, &injected

	fieldErrors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

	var fields []string
	for _, fieldError := range fieldErrors {
		fields = append(fields, fieldError.Field)
		if strings.Contains(fieldError.Message, injected) {
			t.Errorf("the message repeats the value: %q", fieldError.Message)
		}
	}
	want := []string{"brain.model", "brain.effort", "agents." + name + ".model", "agents." + name + ".effort"}
	if !slices.Equal(fields, want) {
		t.Fatalf("fields = %q, want %q (errors %+v)", fields, want, fieldErrors)
	}
	if err := config.IsComplete(); err != nil {
		t.Fatalf("a stored value must not stop the start: %v", err)
	}
}
