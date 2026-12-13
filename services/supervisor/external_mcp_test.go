package supervisor_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/mcpclient"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/mcp"
	"telebrain/services/mcpgateway"
	"telebrain/services/supervisor"

	"pkg/rdbms"

	"gorm.io/gorm"
)

const gatewayHost = "box.tail1.ts.net"

// externalFixture is a gateway over its own temporary database with one client, and a call record past its retention.
type externalFixture struct {
	db    *gorm.DB
	token string
}

func newExternalGatewayFixture(t *testing.T) (*externalFixture, func(*supervisor.Dependencies)) {
	t.Helper()
	ctx := context.Background()
	db, err := rdbms.Open(ctx, filepath.Join(t.TempDir(), "gateway.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	if err := migrate.Run(ctx, db, io.Discard); err != nil {
		t.Fatal(err)
	}
	clients := repository.NewMCPClientRepository(db)
	token, err := mcpclient.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	id, err := clients.Add(ctx, mcpclient.NewClient{Name: "claude", TokenSHA256: mcpclient.HashOf(token), TokenHint: mcpclient.HintOf(token), Tools: []string{"datetime_now"}, CreatedAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if err := clients.RecordCall(ctx, mcpclient.Call{ClientID: id, Tool: "old", Outcome: mcpclient.OutcomeOK, At: time.Now().Add(-mcpclient.CallRetention - time.Hour)}); err != nil {
		t.Fatal(err)
	}
	tools := func(salutation string) http.Handler {
		return mcp.NewExternalHandler(nil, nil, mcp.NewGeneralTools(nil, nil, nil, time.Now), clients, salutation, time.Now)
	}
	return &externalFixture{db: db, token: token}, func(dependencies *supervisor.Dependencies) {
		dependencies.ExternalMCP = mcpgateway.NewService(clients, tools)
	}
}

// gatewayConfig is a running configuration with the external gateway on gatewayPort.
func gatewayConfig(port, gatewayPort int, enabled bool) settingsdomain.Config {
	config := buildSettingsConfig(port)
	config.MCPGateway = settingsdomain.MCPGatewayConfig{Enabled: enabled, Port: uint16(gatewayPort), AllowedHosts: []string{gatewayHost}}
	return config
}

func startWithGateway(t *testing.T, config settingsdomain.Config, customize func(*supervisor.Dependencies)) (*harness, string) {
	t.Helper()
	telegram := newFakeTelegram(t, true)
	instance := startSupervisorBuilt(t, telegram.server.URL, &config, nil, nil, nil, nil, nil, customize)
	base := "http://127.0.0.1:" + strconv.Itoa(int(config.MCP.Port))
	instance.waitMode(t, base, "running")
	waitStartupComplete(t, instance, base)
	return instance, base
}

// gatewayRequest sends tools/list to the gateway port with the host header given.
func gatewayRequest(t *testing.T, port int, path, host, token string) (int, string) {
	t.Helper()
	return gatewayPost(t, port, path, host, token, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
}

// gatewayPost sends body to the gateway port with the host header given.
func gatewayPost(t *testing.T, port int, path, host, token, body string) (int, string) {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:"+strconv.Itoa(port)+path, strings.NewReader(body))
	request.Host = host
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	answer, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(answer)
}

// Feature: 外部 MCP 入口的監聽
//
//	Scenario: 預設關閉時沒有任何東西聽在入口的 port（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 沒有啟用外部入口的 running 模式
//	  When 連線入口的 port 與查控制台狀態
//	  Then 連不上；控制台照常回 200
//
// spectra-scenario: external-mcp-gateway / Disabled gateway does not listen
func Test_Supervisor_ExternalMCP_IsOffByDefault(t *testing.T) {
	gatewayPort := reservePort(t)
	_, customize := newExternalGatewayFixture(t)

	instance, base := startWithGateway(t, gatewayConfig(reservePort(t), gatewayPort, false), customize)

	status, err := instance.httpClient.Get(base + "/api/status")
	if err != nil || status.StatusCode != http.StatusOK || isListening(gatewayPort) {
		t.Fatalf("status %v, err %v, listening %v", status, err, isListening(gatewayPort))
	}
	status.Body.Close()
}

// Feature: 外部 MCP 入口的監聽
//
//	Scenario: 啟用後入口只在自己的 port 服務，啟動時清舊紀錄，套用關閉後停止（external-mcp-gateway: Gateway listener is separate and off by default）
//	  Given 啟用外部入口、允許 box.tail1.ts.net 的 running 模式，庫裡有一列過期的呼叫紀錄
//	  When 以該網域呼叫 /mcp、以別的網域呼叫、要 /api/status；查控制台狀態；改成停用後套用
//	  Then 200 列出工具、421、404；控制台 200；過期紀錄被刪；停用後連不上
//
// spectra-scenario: external-mcp-gateway / Enabled gateway serves only its own port
func Test_Supervisor_ExternalMCP_ServesOnItsOwnPort(t *testing.T) {
	gatewayPort := reservePort(t)
	fixture, customize := newExternalGatewayFixture(t)
	config := gatewayConfig(reservePort(t), gatewayPort, true)
	salutation := "阿明"
	config.Brain.OperatorSalutation = &salutation

	instance, base := startWithGateway(t, config, customize)

	if status, answer := gatewayPost(t, gatewayPort, "/mcp", gatewayHost, fixture.token, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`); status != http.StatusOK || !strings.Contains(answer, "這是 阿明 的個人助理 telebrain") {
		t.Fatalf("initialize %d %s", status, answer)
	}

	if running := gatewayStatus(t, instance, base); !running.Enabled || !running.Running || running.Address != "127.0.0.1:"+strconv.Itoa(gatewayPort) || running.Error != "" {
		t.Fatalf("gateway %+v", running)
	}
	listStatus, list := gatewayRequest(t, gatewayPort, "/mcp", gatewayHost, fixture.token)
	wrongHost, _ := gatewayRequest(t, gatewayPort, "/mcp", "127.0.0.1", fixture.token)
	console, _ := gatewayRequest(t, gatewayPort, "/api/status", gatewayHost, fixture.token)
	status, err := instance.httpClient.Get(base + "/api/status")
	if err != nil || status.StatusCode != http.StatusOK {
		t.Fatalf("console %v, err %v", status, err)
	}
	status.Body.Close()
	if listStatus != http.StatusOK || !strings.Contains(list, `"datetime_now"`) || wrongHost != http.StatusMisdirectedRequest || console != http.StatusNotFound {
		t.Fatalf("list %d %s, wrong host %d, console path %d", listStatus, list, wrongHost, console)
	}
	var old int64 = 1
	for deadline := time.Now().Add(waitTimeout); old != 0 && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		fixture.db.Raw(`SELECT COUNT(*) FROM mcp_client_calls WHERE tool_name = 'old'`).Scan(&old)
	}
	if old != 0 {
		t.Fatal("the record past its retention was not purged")
	}

	config.MCPGateway.Enabled = false
	requestJSON[okBody](t, instance, http.MethodPut, base+"/settings/api/config", config)
	requestJSON[okBody](t, instance, http.MethodPost, base+"/settings/api/apply", nil)
	waitForListening(t, gatewayPort, false)
}

// gatewayStatus is the mcp_gateway part of GET /api/status.
func gatewayStatus(t *testing.T, instance *harness, base string) (status struct {
	Enabled, Running bool
	Address, Error   string
}) {
	t.Helper()
	response, err := instance.httpClient.Get(base + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body := struct {
		Gateway any `json:"mcp_gateway"`
	}{Gateway: &status}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return status
}

// Feature: 外部 MCP 入口的監聽
//
//	Scenario: 入口起不來只記錄，其他元件照常，狀態帶原因（external-mcp-gateway: Gateway status is reported）
//	  Given 入口的 port 已被佔用
//	  When 啟動 running 模式
//	  Then 啟動完成、控制台照常；/api/status 的 mcp_gateway 是開啟、未執行、帶錯誤
//
// spectra-scenario: external-mcp-gateway / Listen failure is visible
func Test_Supervisor_ExternalMCP_StartFailureDoesNotStopTheSystem(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })
	_, customize := newExternalGatewayFixture(t)

	instance, base := startWithGateway(t, gatewayConfig(reservePort(t), taken.Addr().(*net.TCPAddr).Port, true), customize)

	if status := instance.waitMode(t, base, "running"); status.Mode != "running" {
		t.Fatalf("status %+v", status)
	}
	if gateway := gatewayStatus(t, instance, base); !gateway.Enabled || gateway.Running || gateway.Address != "" || gateway.Error == "" {
		t.Fatalf("gateway %+v", gateway)
	}
}
