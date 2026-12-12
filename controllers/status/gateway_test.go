package status_test

import (
	"net/http"
	"testing"

	statusctrl "telebrain/controllers/status"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"
)

// Feature: 狀態 API
//
//	Scenario: 外部 MCP 入口的狀態：關閉、運作中、起不來（external-mcp-gateway: Gateway status is reported）
//	  Given 三種入口狀態
//	  When GET /api/status
//	  Then mcp_gateway 帶 enabled、running、address、error；位址為空就不是執行中
//
// spectra-scenario: external-mcp-gateway / Listen failure is visible
func Test_Controller_Get_ReportsTheGatewayState_Table(t *testing.T) {
	tests := []struct {
		name   string
		status runtimedomain.GatewayStatus
		want   statusctrl.GatewayResponse
	}{
		{"off", runtimedomain.GatewayStatus{}, statusctrl.GatewayResponse{}},
		{"running", runtimedomain.GatewayStatus{Enabled: true, Address: "127.0.0.1:8768"}, statusctrl.GatewayResponse{Enabled: true, Running: true, Address: "127.0.0.1:8768"}},
		{"failed", runtimedomain.GatewayStatus{Enabled: true, Error: "port in use"}, statusctrl.GatewayResponse{Enabled: true, Error: "port in use"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, body := getStatus(t, runtimedomain.Snapshot{Mode: entity.ModeRunning, MCPGateway: test.status})

			if status != http.StatusOK || body.MCPGateway != test.want {
				t.Fatalf("status %d, %+v", status, body.MCPGateway)
			}
		})
	}
}
