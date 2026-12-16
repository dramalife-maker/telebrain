package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/middleware"

	"github.com/gofiber/fiber/v3"
)

func newGuardedApp() *fiber.App {
	app := fiber.New()
	app.Use(middleware.SameOrigin)
	app.Get("/ping", func(ctx fiber.Ctx) error { return ctx.SendString("pong") })
	return app
}

// Feature: 同源與 loopback Host 防護
//
//	Scenario: 各種 Host 與 Origin 組合（go-runtime-skeleton: Same-origin and loopback guard）
//	  Given 套用 SameOrigin 的路由
//	  When 以不同的 Host 與 Origin 請求
//	  Then 非 loopback Host 或與 Host 不同的 Origin 回 403；其餘放行
func Test_SameOrigin_Guards_HostAndOrigin_Table(t *testing.T) {
	tests := []struct {
		name       string
		host       string
		origin     string
		wantStatus int
	}{
		{name: "ipv4 loopback with port", host: "127.0.0.1:8765", wantStatus: http.StatusOK},
		{name: "ipv4 loopback without port", host: "127.0.0.1", wantStatus: http.StatusOK},
		{name: "localhost", host: "localhost:8765", wantStatus: http.StatusOK},
		{name: "localhost upper case", host: "LocalHost:8765", wantStatus: http.StatusOK},
		{name: "ipv6 loopback", host: "[::1]:8765", wantStatus: http.StatusOK},
		{name: "matching origin", host: "127.0.0.1:8765", origin: "http://127.0.0.1:8765", wantStatus: http.StatusOK},
		{name: "matching https origin", host: "localhost:1", origin: "https://localhost:1", wantStatus: http.StatusOK},
		{name: "foreign host", host: "evil.example:8765", wantStatus: http.StatusForbidden},
		{name: "foreign host with matching origin", host: "evil.example:8765", origin: "http://evil.example:8765", wantStatus: http.StatusForbidden},
		{name: "foreign suffix of loopback name", host: "127.0.0.1.evil.example", wantStatus: http.StatusForbidden},
		{name: "origin differs from host", host: "127.0.0.1:8765", origin: "http://localhost:8765", wantStatus: http.StatusForbidden},
		{name: "foreign origin", host: "127.0.0.1:8765", origin: "http://evil.example", wantStatus: http.StatusForbidden},
	}
	app := newGuardedApp()
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/ping", nil)
			request.Host = testCase.host
			if testCase.origin != "" {
				request.Header.Set("Origin", testCase.origin)
			}

			response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatalf("Test: %v", err)
			}
			defer response.Body.Close()

			if response.StatusCode != testCase.wantStatus {
				body, _ := io.ReadAll(response.Body)
				t.Fatalf("status = %d (%s), want %d", response.StatusCode, body, testCase.wantStatus)
			}
		})
	}
}

// Feature: 同源與 loopback Host 防護
//
//	Scenario: 不存在的路由同樣被擋
//	  Given 套用 SameOrigin 的路由
//	  When 以外部 Host 請求不存在的路徑
//	  Then 回 403 而不是 404
func Test_SameOrigin_Guards_UnknownRoute_ForeignHost(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/missing", nil)
	request.Host = "evil.example"

	response, err := newGuardedApp().Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatalf("Test: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", response.StatusCode)
	}
}
