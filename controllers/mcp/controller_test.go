package mcp_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	mcpctrl "telebrain/controllers/mcp"

	"github.com/gofiber/fiber/v3"
)

type token string

func (provider token) MCPToken() string { return string(provider) }

func newApp(provider token) *fiber.App {
	inner := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(writer, "inner")
	})
	app := fiber.New()
	app.All("/mcp", mcpctrl.NewController(provider, inner).Serve)
	return app
}

// Feature: MCP 端點存取
//
//	Scenario: 依 token 與 Origin 決定放行（go-todos-mcp-events: MCP todo tools parity）
//	  Given token 為 secret 的端點與尚未設定 token 的端點
//	  When 以正確 token、錯誤 token、無 token、帶 Origin 的請求呼叫
//	  Then 正確 token 交給 MCP handler；錯誤或缺少回 401；帶 Origin 回 403；未設定 token 回 404
func Test_Controller_Serve_GuardsRequests_Table(t *testing.T) {
	tests := []struct {
		name       string
		provider   token
		header     map[string]string
		wantStatus int
	}{
		{name: "correct token", provider: "secret", header: map[string]string{"Authorization": "Bearer secret"}, wantStatus: http.StatusTeapot},
		{name: "wrong token", provider: "secret", header: map[string]string{"Authorization": "Bearer other"}, wantStatus: http.StatusUnauthorized},
		{name: "missing token", provider: "secret", wantStatus: http.StatusUnauthorized},
		{name: "wrong scheme", provider: "secret", header: map[string]string{"Authorization": "secret"}, wantStatus: http.StatusUnauthorized},
		{name: "origin present", provider: "secret", header: map[string]string{"Authorization": "Bearer secret", "Origin": "http://127.0.0.1"}, wantStatus: http.StatusForbidden},
		{name: "not configured", provider: "", header: map[string]string{"Authorization": "Bearer "}, wantStatus: http.StatusNotFound},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader("{}"))
			for name, value := range testCase.header {
				request.Header.Set(name, value)
			}

			response, err := newApp(testCase.provider).Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()

			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
		})
	}
}
