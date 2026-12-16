package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/middleware"

	"github.com/gofiber/fiber/v3"
)

// Feature: 建議一鍵代發的控制台路由防護
//
//	Scenario: 沒有 Origin、Origin 不等於控制台、沒有或帶錯 token 的請求都被拒
//	  Given 以 token abc 保護的路由，Host 為 127.0.0.1:8765
//	  When 送出各種缺少或錯誤 Origin 與 X-Telebrain-Send-Token 的請求，與兩者都對的請求
//	  Then 前者全部 403 且處理函式沒被呼叫；後者通過
//
// spectra-scenario: advice-send / Request without the send token is refused
func Test_RequireSendToken_RefusesWhatIsNotTheConsolePage(t *testing.T) {
	const host = "127.0.0.1:8765"
	tests := []struct {
		name   string
		origin string
		token  string
		want   int
	}{
		{"origin and token match", "http://" + host, "abc", http.StatusOK},
		{"no origin", "", "abc", http.StatusForbidden},
		{"another origin", "http://127.0.0.1:9999", "abc", http.StatusForbidden},
		{"https origin", "https://" + host, "abc", http.StatusForbidden},
		{"foreign origin", "https://evil.example", "abc", http.StatusForbidden},
		{"no token", "http://" + host, "", http.StatusForbidden},
		{"wrong token", "http://" + host, "abd", http.StatusForbidden},
		{"token with a suffix", "http://" + host, "abcd", http.StatusForbidden},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			called := false
			app := fiber.New()
			app.Post("/send", middleware.RequireSendToken("abc"), func(ctx fiber.Ctx) error {
				called = true
				return ctx.SendStatus(http.StatusOK)
			})
			request := httptest.NewRequest(http.MethodPost, "/send", nil)
			request.Host = host
			if testCase.origin != "" {
				request.Header.Set("Origin", testCase.origin)
			}
			if testCase.token != "" {
				request.Header.Set(middleware.SendTokenHeader, testCase.token)
			}

			response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})

			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode != testCase.want || called != (testCase.want == http.StatusOK) {
				t.Fatalf("status %d, called %v", response.StatusCode, called)
			}
		})
	}
}

// Feature: 建議一鍵代發的控制台路由防護
//
//	Scenario: 沒有設定 token 的防護什麼都不放行
//	  Given 以空 token 保護的路由
//	  When 帶空 token 的請求送來
//	  Then 403
func Test_RequireSendToken_AnEmptyTokenAdmitsNothing(t *testing.T) {
	app := fiber.New()
	app.Post("/send", middleware.RequireSendToken(""), func(ctx fiber.Ctx) error { return ctx.SendStatus(http.StatusOK) })
	request := httptest.NewRequest(http.MethodPost, "/send", nil)
	request.Host = "127.0.0.1:8765"
	request.Header.Set("Origin", "http://127.0.0.1:8765")

	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})

	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", response.StatusCode)
	}
}
