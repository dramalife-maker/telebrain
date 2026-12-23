package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const providerAndAgentJSON = `"providers":[{"id":1,"kind":"claude-code","name":"Claude Code"}],"agents":{"a":{"provider_id":1}}`

// Feature: AI Provider 設定
//
//	Scenario: 新安裝每個 kind 一個預設 Provider（settings-sqlite-store: AI Providers hold how a tool is launched）
//	  When 取得預設 Provider
//	  Then 依序是 id 1 到 5 的五個 kind，名稱為各自的顯示名稱，指令空白、args 為 null、沒有環境變數
//
// spectra-scenario: settings-sqlite-store / Fresh database has four providers
func Test_DefaultProviders_OnePerKind(t *testing.T) {
	want := []ProviderConfig{
		{ID: 1, Kind: ProfileClaudeCode, Name: "Claude Code", Env: EnvVars{}},
		{ID: 2, Kind: ProfileCursor, Name: "Cursor", Env: EnvVars{}},
		{ID: 3, Kind: ProfileAgy, Name: "Antigravity", Env: EnvVars{}},
		{ID: 5, Kind: ProfileCodex, Name: "Codex", Env: EnvVars{}},
	}

	got := DefaultProviders()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("providers = %+v", got)
	}
}

// Feature: AI Provider 設定
//
//	Scenario: 指令與 args 的預設值（settings-sqlite-store: Agent args null means profile defaults）
//	  Given 指令空白或只有空白、args 為 null、空清單或自訂的 Provider
//	  When 取得啟動方式
//	  Then 空白指令用 kind 的預設；null args 用 kind 的預設；空清單就是沒有參數；自訂值原樣使用
//
// spectra-scenario: settings-sqlite-store / Null args_json uses kind defaults
// spectra-scenario: settings-sqlite-store / Empty array args_json is explicit
func Test_ProviderConfig_Launch_Table(t *testing.T) {
	tests := []struct {
		name        string
		provider    ProviderConfig
		wantCommand string
		wantArgs    []string
		wantEnv     []string
	}{
		{name: "cursor defaults", provider: ProviderConfig{Kind: ProfileCursor}, wantCommand: "agent", wantArgs: []string{"acp"}},
		{name: "claude defaults", provider: ProviderConfig{Kind: ProfileClaudeCode}, wantCommand: "claude-agent-acp", wantArgs: []string{"--allowedTools", "mcp__*"}},
		{name: "blank command is the default", provider: ProviderConfig{Kind: ProfileAgy, Command: "  "}, wantCommand: "agy", wantArgs: []string{"acp"}},
		{name: "empty args stay empty", provider: ProviderConfig{Kind: ProfileCursor, Args: []string{}}, wantCommand: "agent", wantArgs: []string{}},
		{name: "custom values", provider: ProviderConfig{Kind: ProfileCursor, Command: " my-agent ", Args: []string{"--x"}}, wantCommand: "my-agent", wantArgs: []string{"--x"}},
		{name: "environment sorted by name", provider: ProviderConfig{Kind: ProfileCodex, Env: EnvVars{"B": "2", "A": "1=x"}}, wantCommand: "codex", wantArgs: []string{}, wantEnv: []string{"A=1=x", "B=2"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			launch := testCase.provider.Launch()

			if launch.Command != testCase.wantCommand || !reflect.DeepEqual(launch.Args, testCase.wantArgs) || !reflect.DeepEqual(launch.Env, testCase.wantEnv) {
				t.Fatalf("launch = %+v", launch)
			}
		})
	}
}

// Feature: AI Provider 設定
//
//	Scenario: 依 id 找 Provider、依 kind 找預設 Provider、依 agent 找 kind
//	  Given 同一個 kind 有兩筆 Provider，id 小的排在後面
//	  When 查詢
//	  Then 預設是 id 最小的那筆；agent 的 kind 取自它的 Provider；找不到時回報沒有
func Test_Config_ProviderLookups(t *testing.T) {
	config := Config{
		Providers: []ProviderConfig{{ID: 9, Kind: ProfileCursor, Name: "Cursor (2)"}, {ID: 2, Kind: ProfileCursor, Name: "Cursor"}},
		Agents:    map[string]AgentConfig{"a": {ProviderID: 9}, "lost": {ProviderID: 7}},
	}

	byID, found := config.Provider(9)
	byKind, hasDefault := config.DefaultProvider(ProfileCursor)
	_, hasCodex := config.DefaultProvider(ProfileCodex)
	kind := config.AgentKind("a")

	if !found || byID.Name != "Cursor (2)" || !hasDefault || byKind.ID != 2 || hasCodex || kind != ProfileCursor {
		t.Fatalf("byID %+v byKind %+v codex %v kind %q", byID, byKind, hasCodex, kind)
	}
	if config.AgentKind("lost") != "" || config.AgentKind("ghost") != "" {
		t.Fatal("an agent without a provider has no kind")
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: 舊的 agent 欄位被當成未知欄位拒絕（settings-sqlite-store: Settings API carries providers）
//	  Given 帶 command、args 或 profile 的 agent
//	  When 解碼成 Config
//	  Then 每一個都回 unknown field 錯誤並列出可用欄位
//
// spectra-scenario: settings-sqlite-store / Old agent shape rejected
// spectra-scenario: settings-sqlite-store / Agent without launch fields
func Test_Config_UnmarshalJSON_RejectsTheOldAgentFields(t *testing.T) {
	for _, key := range []string{"command", "args", "profile"} {
		t.Run(key, func(t *testing.T) {
			var config Config

			err := json.Unmarshal([]byte(buildConfigJSON(t, map[string]any{"agents": map[string]any{"a": map[string]any{"provider_id": 1, key: "x"}}})), &config)

			want := "unknown field `" + key + "`, expected one of `provider_id`, `model`, `effort`, `good_at`, `enabled`, `id`, `home_dir`, `projects`"
			if err == nil || err.Error() != want {
				t.Fatalf("error = %v", err)
			}
		})
	}
	encoded, err := json.Marshal(AgentConfig{ProviderID: 1})
	if err != nil || string(encoded) != `{"provider_id":1,"model":null,"effort":null,"good_at":"","enabled":false}` {
		t.Fatalf("agent JSON = %s %v", encoded, err)
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: providers 的嚴格解碼（settings-sqlite-store: Settings API carries providers）
//	  Given 只有必填欄位的 Provider、缺必填欄位、未知欄位、未知 kind、env 為 null
//	  When 解碼成 Config
//	  Then 省略的指令為空、args 為 null、env 是空物件；其餘依序報錯
func Test_Config_UnmarshalJSON_Providers_Table(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		want     string
	}{
		{name: "required only", provider: `{"id":3,"kind":"codex","name":"Codex"}`},
		{name: "null env", provider: `{"id":3,"kind":"codex","name":"Codex","env":null}`},
		{name: "missing id", provider: `{"kind":"codex","name":"Codex"}`, want: "missing field `id`"},
		{name: "missing kind", provider: `{"id":3,"name":"Codex"}`, want: "missing field `kind`"},
		{name: "missing name", provider: `{"id":3,"kind":"codex"}`, want: "missing field `name`"},
		{name: "unknown field", provider: `{"id":3,"kind":"codex","name":"Codex","enabled":true}`, want: "unknown field `enabled`, expected one of `id`, `kind`, `name`, `command`, `args`, `env`, `config_dir`"},
		{name: "unknown kind", provider: `{"id":3,"kind":"nope","name":"N"}`, want: "unknown variant `nope`, expected one of `claude-code`, `cursor`, `agy`, `codex`"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var config Config

			err := json.Unmarshal([]byte(`{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""},"brain":{},"providers":[`+testCase.provider+`],"agents":{}}`), &config)

			if testCase.want != "" {
				if err == nil || err.Error() != testCase.want {
					t.Fatalf("error = %v", err)
				}
				return
			}
			want := []ProviderConfig{{ID: 3, Kind: ProfileCodex, Name: "Codex", Env: EnvVars{}}}
			if err != nil || !reflect.DeepEqual(config.Providers, want) {
				t.Fatalf("providers = %+v %v", config.Providers, err)
			}
		})
	}
}

// Feature: 設定 JSON 形狀
//
//	Scenario: agent 必須指定 Provider，其餘取預設值
//	  Given 只有 provider_id 的 agent，以及沒有 provider_id 的 agent
//	  When 解碼成 Config
//	  Then 前者啟用；後者回 missing field
func Test_Config_UnmarshalJSON_AgentNeedsAProvider(t *testing.T) {
	var config Config
	whole := `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""},"brain":{},` + providerAndAgentJSON + `}`

	err := json.Unmarshal([]byte(whole), &config)
	missingErr := json.Unmarshal([]byte(strings.Replace(whole, `"a":{"provider_id":1}`, `"a":{}`, 1)), &Config{})

	if err != nil || !config.Agents["a"].Enabled || config.Agents["a"].ProviderID != 1 {
		t.Fatalf("agent = %+v %v", config.Agents["a"], err)
	}
	if missingErr == nil || !strings.Contains(missingErr.Error(), "missing field `provider_id`") {
		t.Fatalf("error = %v", missingErr)
	}
}

// Feature: 設定驗證
//
//	Scenario: 存檔前檢查 Provider 與 agent 的引用（settings-sqlite-store: Agents reference a provider、Settings API carries providers）
//	  Given 一份合法設定逐項改壞
//	  When 呼叫 ValidateForSave
//	  Then 回報對應欄位的錯誤；訊息不含任何環境變數的值
//
// spectra-scenario: settings-sqlite-store / Unknown provider rejected
func Test_Config_ValidateForSave_Providers_Table(t *testing.T) {
	const secretValue = "sk-very-secret-value"
	tests := []struct {
		name      string
		mutate    func(config *Config)
		wantField string
		wantText  string
	}{
		{name: "valid with a second provider of a kind", mutate: func(config *Config) {
			config.Providers = append(config.Providers, ProviderConfig{ID: 6, Kind: ProfileCodex, Name: "Codex (2)", Env: EnvVars{"CODEX_HOME": secretValue, "EMPTY": ""}})
		}},
		{name: "agent of an unknown provider", mutate: func(config *Config) { config.Agents["other"] = AgentConfig{ProviderID: 99} }, wantField: "agents", wantText: `agent "other" 指到不存在的 AI Provider（id 99）`},
		{name: "zero id", mutate: func(config *Config) { config.Providers[1].ID = 0 }, wantField: "providers", wantText: "id 必須是正整數"},
		{name: "duplicate id", mutate: func(config *Config) { config.Providers[1].ID = 1 }, wantField: "providers", wantText: "id 1 重複"},
		{name: "blank name", mutate: func(config *Config) { config.Providers[1].Name = "  " }, wantField: "providers", wantText: "名稱不得空白"},
		{name: "duplicate name", mutate: func(config *Config) { config.Providers[1].Name = " Claude Code " }, wantField: "providers", wantText: `名稱 "Claude Code" 重複`},
		{name: "unknown kind", mutate: func(config *Config) { config.Providers[1].Kind = "nope" }, wantField: "providers", wantText: `kind "nope"`},
		{name: "blank variable name", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{" ": secretValue} }, wantField: "providers", wantText: "環境變數名稱"},
		{name: "variable name with equals", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{"A=B": secretValue} }, wantField: "providers", wantText: "環境變數名稱"},
		{name: "variable name with surrounding spaces", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{" A": secretValue} }, wantField: "providers", wantText: "環境變數名稱"},
		{name: "names that differ in case", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{"Path": secretValue, "PATH": secretValue} }, wantField: "providers", wantText: "只差大小寫"},
		{name: "value with NUL", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{"A": secretValue + "\x00"} }, wantField: "providers", wantText: `"A"`},
		{name: "mask left as a value", mutate: func(config *Config) { config.Providers[0].Env = EnvVars{"A": SecretMask} }, wantField: "providers", wantText: "遮罩保留值"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			config := buildValidConfig()
			testCase.mutate(&config)

			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

			if testCase.wantField == "" {
				if len(errors) != 0 {
					t.Fatalf("errors = %v", errors)
				}
				return
			}
			if len(errors) != 1 || errors[0].Field != testCase.wantField || !strings.Contains(errors[0].Message, testCase.wantText) || strings.Contains(errors[0].Message, secretValue) {
				t.Fatalf("errors = %+v", errors)
			}
		})
	}
}

// Feature: Provider 環境變數是機密
//
//	Scenario: 讀取時遮罩、存回遮罩保留原值、新值覆寫、可刪除（settings-sqlite-store: Provider environment variables are secrets）
//	  Given 帶兩個環境變數的 Provider
//	  When 遮罩後，改掉一個值、刪掉另一個、保留遮罩，再以原設定還原
//	  Then 遮罩版沒有任何明文且原設定不變；遮罩的值還原、改過的值保留、刪掉的不回來
//
// spectra-scenario: settings-sqlite-store / Value masked on read
// spectra-scenario: settings-sqlite-store / Masked value kept on save
func Test_Config_ProviderEnvironmentSecrets(t *testing.T) {
	original := buildValidConfig()
	original.Providers[0].Env = EnvVars{"ANTHROPIC_API_KEY": "sk-original", "CLAUDE_CONFIG_DIR": `D:\claude-work`, "EMPTY": ""}
	original.Providers[3].Env = EnvVars{"CODEX_HOME": `D:\codex`}

	masked := original.Masked()

	encoded, err := json.Marshal(masked)
	if err != nil || strings.Contains(string(encoded), "sk-original") || strings.Contains(string(encoded), "claude-work") || strings.Contains(string(encoded), `D:\\codex`) {
		t.Fatalf("masked JSON leaks a value: %s %v", encoded, err)
	}
	wantMasked := EnvVars{"ANTHROPIC_API_KEY": SecretMask, "CLAUDE_CONFIG_DIR": SecretMask, "EMPTY": SecretMask}
	if !reflect.DeepEqual(masked.Providers[0].Env, wantMasked) || original.Providers[0].Env["ANTHROPIC_API_KEY"] != "sk-original" {
		t.Fatalf("masked %v original %v", masked.Providers[0].Env, original.Providers[0].Env)
	}

	next := masked
	next.Providers[0].Env["CLAUDE_CONFIG_DIR"] = `D:\claude-home`
	delete(next.Providers[0].Env, "EMPTY")
	next.Providers[0].Env["ADDED"] = SecretMask
	next.Providers[0], next.Providers[3] = next.Providers[3], next.Providers[0]
	next.KeepMaskedSecrets(original)

	want := EnvVars{"ANTHROPIC_API_KEY": "sk-original", "CLAUDE_CONFIG_DIR": `D:\claude-home`, "ADDED": SecretMask}
	if !reflect.DeepEqual(next.Providers[3].Env, want) || next.Providers[0].Env["CODEX_HOME"] != `D:\codex` {
		t.Fatalf("restored %v %v", next.Providers[3].Env, next.Providers[0].Env)
	}
}

// Feature: Claude Provider 的帳號資料夾
//
//	Scenario: 有帳號資料夾的 claude-code Provider 啟動時多一個 CLAUDE_CONFIG_DIR（排在環境變數之後、展開後的絕對路徑）；空白的照舊；~ 展開成家目錄
//	  Given 帶資料夾、帶 ~ 資料夾、空白資料夾（還有環境變數）的 claude-code Provider
//	  When 取得啟動方式
//	  Then 帶資料夾的環境變數最後一項是 CLAUDE_CONFIG_DIR=<展開後的路徑>，ConfigDir 同；空白的沒有，也沒有 ConfigDir
//
// spectra-scenario: settings-sqlite-store / Work account launches with its folder
// spectra-scenario: settings-sqlite-store / Empty folder keeps the default login
func Test_ProviderConfig_Launch_ConfigDir(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "claude-work")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}

	work := ProviderConfig{Kind: ProfileClaudeCode, Name: "Claude（工作）", ConfigDir: "  " + folder + string(filepath.Separator) + " ", Env: EnvVars{"ANTHROPIC_API_KEY": "k", "ZZZ": "z"}}.Launch()
	tilde := ProviderConfig{Kind: ProfileClaudeCode, ConfigDir: "~/.claude-work"}.Launch()
	empty := ProviderConfig{Kind: ProfileClaudeCode, Name: "Claude Code", ConfigDir: "  ", Env: EnvVars{"A": "1"}}.Launch()
	other := ProviderConfig{Kind: ProfileCodex, ConfigDir: folder}.Launch()

	if want := []string{"ANTHROPIC_API_KEY=k", "ZZZ=z", "CLAUDE_CONFIG_DIR=" + folder}; !reflect.DeepEqual(work.Env, want) || work.ConfigDir != folder || work.Name != "Claude（工作）" {
		t.Errorf("work launch = %+v", work)
	}
	if want := filepath.Join(home, ".claude-work"); tilde.ConfigDir != want || !reflect.DeepEqual(tilde.Env, []string{"CLAUDE_CONFIG_DIR=" + want}) {
		t.Errorf("tilde launch = %+v", tilde)
	}
	if !reflect.DeepEqual(empty.Env, []string{"A=1"}) || empty.ConfigDir != "" {
		t.Errorf("empty launch = %+v", empty)
	}
	if other.Env != nil || other.ConfigDir != "" {
		t.Errorf("a provider of another kind got a folder: %+v", other)
	}
}

// Feature: Claude Provider 的帳號資料夾
//
//	Scenario: 存檔前檢查帳號資料夾：只有 claude-code、必須是絕對路徑、兩個 Provider 不能同一個（展開與清理後比，Windows 不分大小寫）、環境變數不能設 CLAUDE_CONFIG_DIR（不分大小寫）
//	  Given 一份合法設定逐項改壞
//	  When 呼叫 ValidateForSave
//	  Then 合法的沒有錯；壞的回報 providers 的錯誤，點名 Provider，訊息不含環境變數的值
//
// spectra-scenario: settings-sqlite-store / Folder in the environment variables is refused
// spectra-scenario: settings-sqlite-store / Relative folder is refused
func Test_Config_ValidateForSave_ConfigDir_Table(t *testing.T) {
	const secretValue = "sk-very-secret-value"
	folder := filepath.Join(t.TempDir(), "claude-work")
	tests := []struct {
		name     string
		mutate   func(config *Config)
		wantText string
	}{
		{name: "an absolute folder", mutate: func(config *Config) { config.Providers[0].ConfigDir = folder }},
		{name: "a home folder", mutate: func(config *Config) { config.Providers[0].ConfigDir = "~/.claude-work" }},
		{name: "two different folders", mutate: func(config *Config) {
			config.Providers = append(config.Providers, ProviderConfig{ID: 6, Kind: ProfileClaudeCode, Name: "Claude（個人）", ConfigDir: folder + "-2"})
			config.Providers[0].ConfigDir = folder
		}},
		{name: "relative folder", mutate: func(config *Config) { config.Providers[0].ConfigDir = "claude-work" }, wantText: "絕對路徑"},
		{name: "folder of a codex provider", mutate: func(config *Config) { config.Providers[3].ConfigDir = folder }, wantText: "只有 claude-code"},
		{name: "same folder twice", mutate: func(config *Config) {
			config.Providers = append(config.Providers, ProviderConfig{ID: 6, Kind: ProfileClaudeCode, Name: "Claude（個人）", ConfigDir: folder + string(filepath.Separator)})
			config.Providers[0].ConfigDir = folder
		}, wantText: "帳號資料夾重複"},
		{name: "folder in the variables", mutate: func(config *Config) {
			config.Providers[0].Env = EnvVars{"claude_config_dir": secretValue}
		}, wantText: "不能設 CLAUDE_CONFIG_DIR"},
	}
	if runtime.GOOS == "windows" {
		tests = append(tests, struct {
			name     string
			mutate   func(config *Config)
			wantText string
		}{name: "same folder in another case", mutate: func(config *Config) {
			config.Providers = append(config.Providers, ProviderConfig{ID: 6, Kind: ProfileClaudeCode, Name: "Claude（個人）", ConfigDir: strings.ToUpper(folder)})
			config.Providers[0].ConfigDir = strings.ToLower(folder)
		}, wantText: "帳號資料夾重複"})
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			config := buildValidConfig()
			testCase.mutate(&config)

			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

			if testCase.wantText == "" {
				if len(errors) != 0 {
					t.Fatalf("errors = %v", errors)
				}
				return
			}
			if len(errors) != 1 || errors[0].Field != "providers" || !strings.Contains(errors[0].Message, testCase.wantText) || strings.Contains(errors[0].Message, secretValue) {
				t.Fatalf("errors = %+v", errors)
			}
			if !strings.Contains(errors[0].Message, "Claude") && !strings.Contains(errors[0].Message, "Codex") {
				t.Errorf("the message does not name the provider: %q", errors[0].Message)
			}
		})
	}
}

// Feature: Claude Provider 的帳號資料夾
//
//	Scenario: 網路路徑與裝置路徑不是帳號資料夾（claude-account-dir: Network folder is refused）
//	  Given Windows 上的各種網路與裝置路徑寫法
//	  When 展開帳號資料夾
//	  Then 都不通過；磁碟代號開頭的本機路徑通過；存檔被擋並點名 Provider；Launch 不加 CLAUDE_CONFIG_DIR 並標記拒絕
//
// spectra-scenario: settings-sqlite-store / Network folder is refused
func Test_ExpandConfigDir_RefusesNetworkAndDevicePaths(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("network and device paths are a Windows form")
	}
	for _, dir := range []string{`//server/share`, `/\server\share`, `\\server\share`, `\\server\share\claude`, `\\?\C:\x`, `\\.\C:\x`, `//?/C:/x`} {
		t.Run(dir, func(t *testing.T) {
			if expanded, ok := ExpandConfigDir(dir); ok {
				t.Fatalf("ExpandConfigDir(%q) = %q, true", dir, expanded)
			}
			config := buildValidConfig()
			config.Providers[0].ConfigDir = dir
			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})
			if len(errors) != 1 || errors[0].Field != "providers" || !strings.Contains(errors[0].Message, "Claude Code") || !strings.Contains(errors[0].Message, "網路路徑") {
				t.Fatalf("errors = %+v", errors)
			}
			launch := config.Providers[0].Launch()
			if !launch.ConfigDirRefused || slices.ContainsFunc(launch.Env, func(entry string) bool { return strings.HasPrefix(entry, ConfigDirVariable+"=") }) {
				t.Fatalf("launch = %+v", launch)
			}
		})
	}
	for _, dir := range []string{`C:\claude`, `d:/claude/work`, `C:\`} {
		if _, ok := ExpandConfigDir(dir); !ok {
			t.Errorf("ExpandConfigDir(%q) refused a local path", dir)
		}
	}
}
