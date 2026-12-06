package settings

import (
	"encoding/json"
	"testing"
)

// Feature: 手機 Mini App 設定驗證
//
//	Scenario: 啟用需要對外網址與 bot；port 與網址有格式限制
//	  Given 一份合法設定逐項改 miniapp 區塊
//	  When 呼叫 ValidateForSave
//	  Then 錯誤落在對應欄位；啟用時沒有網址的訊息為「啟用手機 Mini App 需要先設定對外網址與 Telegram bot」；合法的組合沒有錯誤
//
// spectra-scenario: telegram-mini-app / Enabling without a public URL is rejected
func Test_Config_ValidateForSave_MiniApp_Table(t *testing.T) {
	const enableMessage = "啟用手機 Mini App 需要先設定對外網址與 Telegram bot"
	on := func(config *Config) {
		config.MiniApp.Enabled, config.MiniApp.PublicURL = true, "https://tb.example.com"
	}
	tests := []struct {
		name        string
		mutate      func(config *Config)
		wantField   string
		wantMessage string
	}{
		{name: "defaults", mutate: func(*Config) {}},
		{name: "enabled with an https url", mutate: on},
		{name: "enabled with a port in the url and a path", mutate: func(config *Config) {
			on(config)
			config.MiniApp.PublicURL = "https://tb.example.com:8443/app"
		}},
		{name: "disabled with a url", mutate: func(config *Config) { config.MiniApp.PublicURL = "https://tb.example.com" }},
		{name: "enabled without a url", mutate: func(config *Config) { config.MiniApp.Enabled = true }, wantField: "miniapp.enabled", wantMessage: enableMessage},
		{name: "enabled with a blank url", mutate: func(config *Config) { on(config); config.MiniApp.PublicURL = "  " }, wantField: "miniapp.enabled", wantMessage: enableMessage},
		{name: "enabled without a bot token", mutate: func(config *Config) { on(config); config.Chat.Token = "" }, wantField: "miniapp.enabled", wantMessage: enableMessage},
		{name: "enabled without an owner id", mutate: func(config *Config) { on(config); config.Chat.AdminID = 0 }, wantField: "miniapp.enabled", wantMessage: enableMessage},
		{name: "port equal to the mcp port", mutate: func(config *Config) { config.MiniApp.Port = config.MCP.Port }, wantField: "miniapp.port"},
		{name: "port below 1024", mutate: func(config *Config) { config.MiniApp.Port = 1023 }, wantField: "miniapp.port"},
		{name: "port zero", mutate: func(config *Config) { config.MiniApp.Port = 0 }, wantField: "miniapp.port"},
		{name: "port 1024", mutate: func(config *Config) { config.MiniApp.Port = 1024 }},
		{name: "port 65535", mutate: func(config *Config) { config.MiniApp.Port = 65535 }},
		{name: "http url", mutate: func(config *Config) { config.MiniApp.PublicURL = "http://tb.example.com" }, wantField: "miniapp.public_url"},
		{name: "url without a scheme", mutate: func(config *Config) { config.MiniApp.PublicURL = "tb.example.com" }, wantField: "miniapp.public_url"},
		{name: "https without a host", mutate: func(config *Config) { config.MiniApp.PublicURL = "https://" }, wantField: "miniapp.public_url"},
		{name: "url with a query", mutate: func(config *Config) { config.MiniApp.PublicURL = "https://tb.example.com/?a=1" }, wantField: "miniapp.public_url"},
		{name: "url with a fragment", mutate: func(config *Config) { config.MiniApp.PublicURL = "https://tb.example.com/#x" }, wantField: "miniapp.public_url"},
		{name: "url with credentials", mutate: func(config *Config) { config.MiniApp.PublicURL = "https://me:pw@tb.example.com" }, wantField: "miniapp.public_url"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			config := buildValidConfig()
			testCase.mutate(&config)

			errors := config.ValidateForSave(SaveOptions{IsPortAvailable: func(uint16) bool { return true }})

			var got []FieldError
			for _, fieldError := range errors {
				if len(fieldError.Field) >= 7 && fieldError.Field[:7] == "miniapp" {
					got = append(got, fieldError)
				}
			}
			if testCase.wantField == "" {
				if len(errors) != 0 {
					t.Fatalf("errors = %v", errors)
				}
				return
			}
			if len(got) != 1 || got[0].Field != testCase.wantField || (testCase.wantMessage != "" && got[0].Message != testCase.wantMessage) {
				t.Fatalf("miniapp errors = %v, want field %s", got, testCase.wantField)
			}
		})
	}
}

// Feature: 手機 Mini App 設定的 JSON 形狀
//
//	Scenario: 設定本文沒有 miniapp 區塊時取預設；區塊裡的未知欄位被拒
//	  Given 缺 miniapp 的設定本文，與帶了未知欄位的 miniapp 區塊
//	  When 解碼
//	  Then 前者是預設值（關閉、8767、空網址）；後者回報未知欄位
func Test_Config_UnmarshalJSON_MiniApp(t *testing.T) {
	template, err := json.Marshal(NewFirstRunConfig())
	if err != nil {
		t.Fatal(err)
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(template, &sections); err != nil {
		t.Fatal(err)
	}
	delete(sections, "miniapp")
	withoutBlock, _ := json.Marshal(sections)
	sections["miniapp"] = json.RawMessage(`{"enabled":false,"turbo":true}`)
	withUnknown, _ := json.Marshal(sections)

	var decoded Config
	err = json.Unmarshal(withoutBlock, &decoded)
	unknownErr := json.Unmarshal(withUnknown, &Config{})

	if err != nil || decoded.MiniApp != (MiniAppConfig{Port: 8767}) {
		t.Fatalf("err %v, miniapp %+v", err, decoded.MiniApp)
	}
	if unknownErr == nil {
		t.Fatal("an unknown miniapp field was accepted")
	}
}
