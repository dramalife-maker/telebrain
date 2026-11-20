package contracttests

import (
	"net/http"
	"strconv"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 同源與 Host 防護
//
//	Scenario: 非 loopback 的 Host 被拒絕
//	  Given 運作中的實例
//	  When 以 evil.example 的 Host（帶或不帶 Origin）請求各個 API
//	  Then 全部回 403
//
//	對應 openspec settings-web-ui: Loopback host check for settings APIs
func Test_HostGuard_RejectsRequest_ForeignHost_Table(t *testing.T) {
	verifies(t, "settings-web-ui", "Loopback host check for settings APIs")
	ctx, inst := startInstance(t)
	foreignHost := "evil.example:" + strconv.Itoa(inst.Port)

	tests := []struct {
		name string
		path string
		opts harness.RequestOpts
	}{
		{name: "todos with matching foreign origin", path: "/api/todos", opts: harness.RequestOpts{Host: foreignHost, Origin: "http://" + foreignHost}},
		{name: "status with matching foreign origin", path: "/api/status", opts: harness.RequestOpts{Host: foreignHost, Origin: "http://" + foreignHost}},
		{name: "config with matching foreign origin", path: "/settings/api/config", opts: harness.RequestOpts{Host: foreignHost, Origin: "http://" + foreignHost}},
		{name: "todos without origin", path: "/api/todos", opts: harness.RequestOpts{Host: foreignHost}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response := inst.Console.Call(ctx, t, http.MethodGet, testCase.path, nil, testCase.opts)

			if response.Status != http.StatusForbidden {
				t.Fatalf("GET %s: HTTP %d, want 403", testCase.path, response.Status)
			}
		})
	}
}

// Feature: 同源與 Host 防護
//
//	Scenario: loopback Host 且 Origin 與 Host 相同才被接受
//	  Given 運作中的實例
//	  When 以 127.0.0.1、localhost、LOCALHOST 的 Host 與相同 Origin 請求；另以 Origin 不同於 Host 請求
//	  Then 前者回 200，後者回 403
//
//	對應 openspec settings-web-ui: Loopback host check for settings APIs
func Test_HostGuard_AcceptsRequest_LoopbackHost_Table(t *testing.T) {
	verifies(t, "settings-web-ui", "Loopback host check for settings APIs")
	ctx, inst := startInstance(t)
	port := strconv.Itoa(inst.Port)

	tests := []struct {
		name       string
		host       string
		origin     string
		wantStatus int
	}{
		{name: "ip literal", host: "127.0.0.1:" + port, origin: "http://127.0.0.1:" + port, wantStatus: http.StatusOK},
		{name: "localhost", host: "localhost:" + port, origin: "http://localhost:" + port, wantStatus: http.StatusOK},
		{name: "localhost upper case", host: "LOCALHOST:" + port, origin: "http://LOCALHOST:" + port, wantStatus: http.StatusOK},
		{name: "origin differs from host", host: "127.0.0.1:" + port, origin: "http://localhost:" + port, wantStatus: http.StatusForbidden},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			inst.Console.Expect(ctx, t, testCase.wantStatus, http.MethodGet, "/api/status", nil,
				harness.RequestOpts{Host: testCase.host, Origin: testCase.origin})
		})
	}
}
