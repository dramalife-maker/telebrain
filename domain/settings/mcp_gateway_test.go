package settings

import (
	"slices"
	"testing"
)

// Feature: 外部 MCP 入口的設定
//
//	Scenario: 開啟卻沒有 host、port 超出範圍或與其他 listener 相同、host 帶路徑或帳密字元、主 token 用外部前綴都存不了（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 一份可存的設定與表中各個改動
//	  When 驗證
//	  Then 每個改動回報該欄位的錯誤；合法的開啟設定沒有錯誤
//
// spectra-scenario: external-mcp-gateway / Invalid gateway settings are rejected
// spectra-scenario: external-mcp-gateway / Invalid gateway settings are rejected / rejected values
func Test_ValidateForSave_MCPGateway_Table(t *testing.T) {
	on := func(config *Config) {
		config.MCPGateway.Enabled, config.MCPGateway.AllowedHosts = true, []string{"box.tail1.ts.net"}
	}
	tests := []struct {
		name      string
		mutate    func(config *Config)
		wantField string
	}{
		{name: "defaults", mutate: func(*Config) {}},
		{name: "enabled with a host", mutate: on},
		{name: "enabled with a host and port", mutate: func(config *Config) {
			on(config)
			config.MCPGateway.AllowedHosts = []string{"box.tail1.ts.net:8443", "a.ts.net"}
		}},
		{name: "enabled without a host", mutate: func(config *Config) { config.MCPGateway.Enabled = true }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "enabled with blank hosts", mutate: func(config *Config) { config.MCPGateway.Enabled, config.MCPGateway.AllowedHosts = true, []string{"  "} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "port 1023", mutate: func(config *Config) { config.MCPGateway.Port = 1023 }, wantField: "mcp_gateway.port"},
		{name: "port 1024", mutate: func(config *Config) { config.MCPGateway.Port = 1024 }},
		{name: "port of the main listener", mutate: func(config *Config) { config.MCPGateway.Port = config.MCP.Port }, wantField: "mcp_gateway.port"},
		{name: "port of the mini app", mutate: func(config *Config) { config.MCPGateway.Port = config.MiniApp.Port }, wantField: "mcp_gateway.port"},
		{name: "host with a path", mutate: func(config *Config) { config.MCPGateway.AllowedHosts = []string{"a.ts.net/mcp"} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "host with credentials", mutate: func(config *Config) { config.MCPGateway.AllowedHosts = []string{"me@a.ts.net"} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "host with a query", mutate: func(config *Config) { config.MCPGateway.AllowedHosts = []string{"a.ts.net?x"} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "host with a fragment", mutate: func(config *Config) { config.MCPGateway.AllowedHosts = []string{"a.ts.net#x"} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "host with a space", mutate: func(config *Config) { config.MCPGateway.AllowedHosts = []string{"a.ts.net b.ts.net"} }, wantField: "mcp_gateway.allowed_hosts"},
		{name: "main token with the external prefix", mutate: func(config *Config) { config.MCP.Token = "telebrain-ext-abc" }, wantField: "mcp.token"},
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
			if len(errors) != 1 || errors[0].Field != testCase.wantField {
				t.Fatalf("errors = %v, want field %s", errors, testCase.wantField)
			}
		})
	}
}

// Feature: 外部 MCP 入口的設定列
//
//	Scenario: 沒有列時關閉、port 8768、沒有 host；host 去空白、轉小寫、去重複後存放，沒有 host 就沒有列（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 空的資料列，與一份帶大寫與重複 host 的設定
//	  When 讀列與寫列
//	  Then 預設值如上；寫出的 host 是小寫且不重複
func Test_Registry_MCPGatewayRows(t *testing.T) {
	var fresh Config
	_, freshErr := fresh.ApplyRows(map[string]string{})
	config := buildValidConfig()
	config.MCPGateway = MCPGatewayConfig{Enabled: true, Port: 9000, AllowedHosts: []string{" Box.Tail1.TS.net ", "box.tail1.ts.net", "b.ts.net:8443"}}

	rows, err := config.SettingRows()
	stored := map[string]string{}
	for _, row := range rows {
		stored[row.Key] = row.Text
	}
	var read Config
	_, readErr := read.ApplyRows(stored)

	if freshErr != nil || fresh.MCPGateway.Enabled || fresh.MCPGateway.Port != 8768 || len(fresh.MCPGateway.AllowedHosts) != 0 {
		t.Fatalf("fresh %+v, err %v", fresh.MCPGateway, freshErr)
	}
	want := []string{"box.tail1.ts.net", "b.ts.net:8443"}
	if err != nil || readErr != nil || stored["mcp_gateway.allowed_hosts"] != `["box.tail1.ts.net","b.ts.net:8443"]` || !read.MCPGateway.Enabled || read.MCPGateway.Port != 9000 || !slices.Equal(read.MCPGateway.AllowedHosts, want) {
		t.Fatalf("rows %v, read %+v, errors %v %v", stored, read.MCPGateway, err, readErr)
	}
	if rows, _ := buildValidConfig().SettingRows(); slices.ContainsFunc(rows, func(row SettingRow) bool { return row.Key == "mcp_gateway.allowed_hosts" }) {
		t.Fatal("an empty host list has a row")
	}
}
