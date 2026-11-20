package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	settingsctrl "telebrain/controllers/settings"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v2"
)

type memoryRepository struct{ result settingsdomain.LoadResult }

func (repository *memoryRepository) Load(context.Context) (settingsdomain.LoadResult, error) {
	return repository.result, nil
}

func (repository *memoryRepository) Save(_ context.Context, config settingsdomain.Config) error {
	repository.result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	return nil
}

type fakeRuntime struct{}

func (fakeRuntime) BoundPort() *uint16          { return nil }
func (fakeRuntime) IsPortAvailable(uint16) bool { return true }
func (fakeRuntime) MarkPendingApply()           {}

type fakeApplier struct{ err error }

func (applier fakeApplier) Apply(context.Context) error { return applier.err }

func newTestApp(applier fakeApplier) *fiber.App {
	repository := &memoryRepository{}
	controller := settingsctrl.NewController(
		query.NewGetConfig(repository),
		command.NewSaveConfig(repository, fakeRuntime{}),
		command.NewApplyConfig(applier),
	)
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/settings/api/config", controller.Get)
	app.Put("/settings/api/config", controller.Put)
	app.Post("/settings/api/apply", controller.Apply)
	return app
}

func sendJSON(t *testing.T, app *fiber.App, method, path, body string) (int, map[string]any) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var decoded map[string]any
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("%s %s: decode %q: %v", method, path, content, err)
	}
	return response.StatusCode, decoded
}

const validConfigJSON = `{
  "chat": {"token": "123456:ABCDEFGH", "allowed": {"1001": {"user_ids": [1001]}}, "group_id": 1001, "admin_id": 1001},
  "mcp": {"port": 9100, "token": "__KEEP__"},
  "agents": {"claude-code": {"command": "x"}}
}`

// Feature: 設定 API
//
//	Scenario: GET 回傳首次設定範本（go-runtime-skeleton: Setup mode and settings API）
//	  Given 沒有任何設定
//	  When GET /settings/api/config
//	  Then 回 200，含 ok、source template、notice、遮罩的 config、defaults 與 secret_hints
func Test_Controller_Get_ReturnsTemplateShape_NoSettings(t *testing.T) {
	status, body := sendJSON(t, newTestApp(fakeApplier{}), http.MethodGet, "/settings/api/config", "")

	if status != http.StatusOK || body["ok"] != true || body["source"] != "template" || body["notice"] == nil {
		t.Fatalf("status=%d body=%v", status, body)
	}
	config, _ := body["config"].(map[string]any)
	mcp, _ := config["mcp"].(map[string]any)
	defaults, _ := body["defaults"].(map[string]any)
	hints, _ := body["secret_hints"].(map[string]any)
	if mcp["token"] != "__KEEP__" || defaults["brain_briefing"] == nil || len(hints) != 3 {
		t.Fatalf("body = %v", body)
	}
}

// Feature: 設定 API
//
//	Scenario: PUT 拒絕無法解析的內容
//	  Given 不同的錯誤請求內容
//	  When PUT /settings/api/config
//	  Then 回 400，errors 的第一筆欄位是 general 且訊息為「設定內容無法解析」
func Test_Controller_Put_RejectsUnparsableBody_Table(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "not json", body: `{`},
		{name: "unknown field", body: `{"surprise": 1}`},
		{name: "unknown nested field", body: `{"mcp": {"surprise": 1}}`},
		{name: "wrong type", body: `{"mcp": {"port": "x"}}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			status, body := sendJSON(t, newTestApp(fakeApplier{}), http.MethodPut, "/settings/api/config", testCase.body)

			errorsList, _ := body["errors"].([]any)
			first, _ := errorsList[0].(map[string]any)
			message, _ := first["message"].(string)
			if status != http.StatusBadRequest || body["ok"] != false || first["field"] != "general" || !strings.HasPrefix(message, "設定內容無法解析") {
				t.Fatalf("status=%d body=%v", status, body)
			}
		})
	}
}

// Feature: 設定 API
//
//	Scenario: PUT 驗證失敗回報欄位
//	  Given 缺少 token 與允許聊天的設定
//	  When PUT /settings/api/config
//	  Then 回 400，errors 列出失敗的欄位
func Test_Controller_Put_ReturnsFieldErrors_InvalidSettings(t *testing.T) {
	status, body := sendJSON(t, newTestApp(fakeApplier{}), http.MethodPut, "/settings/api/config", `{"mcp":{"token":"t"}}`)

	errorsList, _ := body["errors"].([]any)
	if status != http.StatusBadRequest || body["ok"] != false || len(errorsList) == 0 {
		t.Fatalf("status=%d body=%v", status, body)
	}
}

// Feature: 設定 API
//
//	Scenario: PUT 成功後 GET 回傳 store 且遮罩 token
//	  Given 合法設定與可用的 port
//	  When PUT 後 GET
//	  Then PUT 回 {ok:true}；GET 的 source 為 store，chat.token 為遮罩值，secret_hints 帶末四碼
func Test_Controller_PutThenGet_ReturnsStoredMasked(t *testing.T) {
	app := newTestApp(fakeApplier{})

	putStatus, putBody := sendJSON(t, app, http.MethodPut, "/settings/api/config", validConfigJSON)
	getStatus, getBody := sendJSON(t, app, http.MethodGet, "/settings/api/config", "")

	if putStatus != http.StatusOK || putBody["ok"] != true {
		t.Fatalf("put: status=%d body=%v", putStatus, putBody)
	}
	config, _ := getBody["config"].(map[string]any)
	chat, _ := config["chat"].(map[string]any)
	hints, _ := getBody["secret_hints"].(map[string]any)
	if getStatus != http.StatusOK || getBody["source"] != "store" || chat["token"] != "__KEEP__" || hints["chat.token"] != "EFGH" {
		t.Fatalf("get: status=%d body=%v", getStatus, getBody)
	}
}

// Feature: 設定 API
//
//	Scenario: apply 的結果以 ok 與 error 回報（HTTP 一律 200）
//	  Given 套用成功或失敗的 Applier
//	  When POST /settings/api/apply
//	  Then 成功回 {ok:true}；失敗回 {ok:false,error:...}
func Test_Controller_Apply_ReportsResult_Table(t *testing.T) {
	tests := []struct {
		name      string
		applier   fakeApplier
		wantOK    bool
		wantError bool
	}{
		{name: "success", applier: fakeApplier{}, wantOK: true},
		{name: "failure", applier: fakeApplier{err: errors.New("port busy")}, wantOK: false, wantError: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			status, body := sendJSON(t, newTestApp(testCase.applier), http.MethodPost, "/settings/api/apply", "")

			if status != http.StatusOK || body["ok"] != testCase.wantOK || (body["error"] != nil) != testCase.wantError {
				t.Fatalf("status=%d body=%v", status, body)
			}
		})
	}
}
