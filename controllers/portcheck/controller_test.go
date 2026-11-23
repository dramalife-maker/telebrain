package portcheck_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	"telebrain/controllers/portcheck"

	"github.com/gofiber/fiber/v3"
)

// ports has the ports in use, and the one the console is served at.
type ports struct {
	busy   map[uint16]bool
	served uint16
}

func (state ports) IsPortAvailable(port uint16) bool { return !state.busy[port] }

func (state ports) IsServedPort(port uint16) bool { return port == state.served }

func check(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	controller := portcheck.NewController(ports{busy: map[uint16]bool{4000: true, 4100: true}, served: 4100})
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/settings/api/check-port", handler.BodyHandler(controller.Check, handler.WithUnmarshalMessage("請求無法解析")))
	request := httptest.NewRequest(http.MethodPost, "/settings/api/check-port", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("body %q: %v", raw, err)
	}
	return response.StatusCode, decoded
}

// Feature: 埠檢查
//
//	Scenario: 被占用的埠不可用、空閒的可用、控制台自己服務的埠視為可用（就算它被自己占著）；host 欄位不影響結果；沒有 port、超出範圍或壞 JSON 回 400（go-console-apis: Console API parity）
//	  Given 4000 與 4100 被占用，控制台服務在 4100
//	  When 檢查 4000（帶 host example.com）、5000、4100、缺 port、70000、壞 JSON
//	  Then available 依序為 false、true、true；其餘三種為 400
func Test_Controller_Check(t *testing.T) {
	busyStatus, busy := check(t, `{"host":"example.com","port":4000}`)
	freeStatus, free := check(t, `{"port":5000}`)
	servedStatus, served := check(t, `{"port":4100}`)

	if busyStatus != http.StatusOK || busy["available"] != false || freeStatus != http.StatusOK || free["available"] != true || servedStatus != http.StatusOK || served["available"] != true {
		t.Fatalf("busy %v, free %v, served %v", busy, free, served)
	}
	for _, body := range []string{`{}`, `{"port":70000}`, `{"port":-1}`, `{"port":`} {
		if status, _ := check(t, body); status != http.StatusBadRequest {
			t.Errorf("%s: status %d", body, status)
		}
	}
}
