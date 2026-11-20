package settings

import (
	"encoding/json"
	"os"
	"reflect"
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

// Feature: 設定 JSON 形狀
//
//	Scenario: 解碼嚴格且缺欄位用預設值
//	  Given 不同的 JSON 內容
//	  When 解碼成 Config
//	  Then 未知欄位被拒；缺少的欄位取預設值；不合法的列舉被拒
func Test_Config_UnmarshalJSON_StrictWithDefaults_Table(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantError bool
		check     func(t *testing.T, config Config)
	}{
		{
			name:  "empty object takes every default",
			input: `{}`,
			check: func(t *testing.T, config Config) {
				if config.MCP.Port != 8765 || config.Scheduler.Timezone != "Asia/Taipei" || config.Heartbeat.IntervalMinutes != 30 {
					t.Fatalf("defaults not applied: %+v", config)
				}
			},
		},
		{
			name:  "agent defaults to enabled claude-code",
			input: `{"agents":{"a":{"command":"x"}}}`,
			check: func(t *testing.T, config Config) {
				agent := config.Agents["a"]
				if !agent.Enabled || agent.Profile != ProfileClaudeCode {
					t.Fatalf("agent = %+v", agent)
				}
			},
		},
		{name: "unknown top-level field", input: `{"extra":1}`, wantError: true},
		{name: "unknown nested field", input: `{"mcp":{"extra":1}}`, wantError: true},
		{name: "invalid profile", input: `{"agents":{"a":{"profile":"nope"}}}`, wantError: true},
		{name: "invalid todo destination", input: `{"inbox":{"todo_destination":"nope"}}`, wantError: true},
		{name: "port out of range", input: `{"mcp":{"port":70000}}`, wantError: true},
		{
			name:  "chat ids as object keys",
			input: `{"chat":{"allowed":{"-100":{"user_ids":[1],"thread_ids":[null,5]}}}}`,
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
			err := json.Unmarshal([]byte(testCase.input), &config)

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

// Feature: 設定秘密欄位
//
//	Scenario: 遮罩、保留與提示（go-runtime-skeleton: Setup mode and settings API）
//	  Given 含 token 的設定
//	  When 遮罩後再以 KeepMaskedSecrets 還原
//	  Then 回傳值不含明文；遮罩值還原成原值；提示只在長度至少 8 字元時給末四碼
func Test_Config_MaskedAndKeep_SecretsRoundtrip(t *testing.T) {
	original := buildValidConfig()
	original.Inbox.UserClientAPIHash = "hash-1234567"
	original.Inbox.TodoMCPToken = "short"

	masked := original.Masked()

	if masked.Chat.Token != SecretMask || masked.MCP.Token != SecretMask || masked.Inbox.UserClientAPIHash != SecretMask || masked.Inbox.TodoMCPToken != SecretMask {
		t.Fatalf("secrets not masked: %+v", masked)
	}
	if original.Chat.Token == SecretMask {
		t.Fatal("Masked changed the receiver")
	}
	masked.KeepMaskedSecrets(original)
	if masked.Chat.Token != original.Chat.Token || masked.MCP.Token != original.MCP.Token || masked.Inbox.TodoMCPToken != "short" {
		t.Fatalf("secrets not restored: %+v", masked)
	}
	hints := original.SecretHints()
	if hints["chat.token"] == nil || *hints["chat.token"] != "EFGH" || hints["inbox.todo_mcp_token"] != nil {
		t.Fatalf("hints = %v", hints)
	}
	if _, hasMCPToken := hints["mcp.token"]; hasMCPToken || len(hints) != 3 {
		t.Fatalf("hints must cover exactly the three secrets: %v", hints)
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
		{name: "zero mcp port", mutate: func(config *Config) { config.MCP.Port = 0 }, wantField: "mcp.port"},
		{name: "zero poll interval", mutate: func(config *Config) { config.Scheduler.PollIntervalSeconds = 0 }, wantField: "scheduler.poll_interval_seconds"},
		{name: "zero lateness", mutate: func(config *Config) { config.Scheduler.MaxLatenessMinutes = 0 }, wantField: "scheduler.max_lateness_minutes"},
		{name: "zero session reset", mutate: func(config *Config) { config.Brain.SessionResetAfterHours = 0 }, wantField: "brain.session_reset_after_hours"},
		{name: "zero heartbeat interval", mutate: func(config *Config) { config.Heartbeat.IntervalMinutes = 0 }, wantField: "heartbeat.interval_minutes"},
		{name: "bad active hours", mutate: func(config *Config) { bad := "25:00-26:00"; config.Heartbeat.ActiveHours = &bad }, wantField: "heartbeat.active_hours"},
		{name: "equal active hours", mutate: func(config *Config) { bad := "08:00-08:00"; config.Heartbeat.ActiveHours = &bad }, wantField: "heartbeat.active_hours"},
		{name: "mcp agent without url", mutate: func(config *Config) { config.Inbox.TodoDestination = TodoDestinationMCPAgent }, wantField: "inbox.todo_mcp_url"},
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
