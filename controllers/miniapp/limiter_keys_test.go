package miniapp

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

// Feature: Mini App 閘道
//
//	Scenario: 登入限流記下的來源位址不受後續請求影響（telegram-mini-app: Session route is rate limited）
//	  Given 依序從長度不同的多個位址登入
//	  When 查限流記下的位址
//	  Then 每個位址都是原來的文字
func Test_LimitSession_KeepsTheAddressesAsTheyArrived(t *testing.T) {
	controller := NewController(nil, Options{})
	app := fiber.New()
	app.Post("/session", controller.limitSession, func(fiber.Ctx) error { return nil })
	addresses := []string{"203.0.113.9", "203.0.113.20", "198.51.100.30", "192.0.2.77"}

	for _, address := range addresses {
		request := httptest.NewRequest(http.MethodPost, "/session", nil)
		request.Header.Set("CF-Connecting-IP", address)
		response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := response.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}

	kept := slices.Sorted(maps.Keys(controller.perAddress.windows))
	if want := slices.Sorted(slices.Values(addresses)); !slices.Equal(kept, want) {
		t.Fatalf("kept %q, want %q", kept, want)
	}
}
