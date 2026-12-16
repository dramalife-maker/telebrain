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
	"time"

	"telebrain/application/settings/command"
	"telebrain/application/settings/query"
	"telebrain/controllers/middleware"
	settingsctrl "telebrain/controllers/settings"
	"telebrain/controllers/settings/dto"
	statusctrl "telebrain/controllers/status"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

type memoryRepository struct {
	result settingsdomain.LoadResult
	// loadErr and saveErr make Load and Save fail when set.
	loadErr, saveErr error
}

func (repository *memoryRepository) Load(context.Context) (settingsdomain.LoadResult, error) {
	return repository.result, repository.loadErr
}

func (repository *memoryRepository) Save(_ context.Context, config settingsdomain.Config) error {
	if repository.saveErr != nil {
		return repository.saveErr
	}
	repository.result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	return nil
}

type fakeRuntime struct{}

func (fakeRuntime) BoundPort() *uint16          { return nil }
func (fakeRuntime) IsPortAvailable(uint16) bool { return true }
func (fakeRuntime) MarkPendingApply()           {}

type fakeApplier struct{ err error }

func (applier fakeApplier) Apply(context.Context) error { return applier.err }

// fixedProvider is a StatusProvider that always reports setup mode.
type fixedProvider struct{}

func (fixedProvider) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.ModeSetup}
}

// newTestApp registers the console routes exactly as the server does.
func newTestApp(applier fakeApplier) *fiber.App {
	app, _ := newTestAppWithRepository(applier)
	return app
}

// newTestAppWithRepository is newTestApp with the repository the app stores into.
func newTestAppWithRepository(applier fakeApplier) (*fiber.App, *memoryRepository) {
	repository := &memoryRepository{}
	controller := settingsctrl.NewController(
		query.NewGetConfig(repository),
		command.NewSaveConfig(repository, fakeRuntime{}),
		command.NewApplyConfig(applier),
		nil,
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	routers.NewConsole(controller, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, routers.Extras{}, fixedProvider{}).Register(app)
	return app, repository
}

// sendJSON sends one request to app and decodes the JSON response body into Response.
func sendJSON[Response any](t *testing.T, app *fiber.App, method, path, body string) (int, Response) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Host = "127.0.0.1:8765"
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	var decoded Response
	if err := json.Unmarshal(content, &decoded); err != nil {
		t.Fatalf("%s %s: decode %q: %v", method, path, content, err)
	}
	return response.StatusCode, decoded
}

const validConfigJSON = `{
  "chat": {"token": "123456:ABCDEFGH", "allowed": {"1001": {"user_ids": [1001]}}, "group_id": 1001, "admin_id": 1001},
  "mcp": {"port": 9100, "token": "__KEEP__"},
  "brain": {},
  "providers": [{"id": 1, "kind": "claude-code", "name": "Claude Code", "command": "x"}],
  "agents": {"claude-code": {"provider_id": 1}}
}`

// Feature: 設定 API
//
//	Scenario: GET 回傳首次設定範本（go-runtime-skeleton: Setup mode and settings API）
//	  Given 沒有任何設定
//	  When GET /settings/api/config
//	  Then 回 200，含 ok、source template、notice、遮罩的 config、defaults 與 secret_hints
func Test_Controller_Get_ReturnsTemplateShape_NoSettings(t *testing.T) {
	status, body := sendJSON[dto.GetConfigResponse](t, newTestApp(fakeApplier{}), http.MethodGet, "/settings/api/config", "")

	if status != http.StatusOK || !body.OK || body.Source != "template" || body.Notice == nil {
		t.Fatalf("status=%d body=%+v", status, body)
	}
	if body.Config.MCP.Token != "__KEEP__" || body.Defaults["brain_briefing"] == "" || len(body.SecretHints) != 2 {
		t.Fatalf("body = %+v", body)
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
			status, body := sendJSON[dto.ErrorsResponse](t, newTestApp(fakeApplier{}), http.MethodPut, "/settings/api/config", testCase.body)

			if status != http.StatusBadRequest || body.OK || len(body.Errors) == 0 {
				t.Fatalf("status=%d body=%+v", status, body)
			}
			if first := body.Errors[0]; first.Field != "general" || !strings.HasPrefix(first.Message, "設定內容無法解析") {
				t.Fatalf("first error = %+v", first)
			}
		})
	}
}

// Feature: 設定 API
//
//	Scenario: PUT 驗證失敗回報欄位（go-runtime-skeleton: Settings save validation parity）
//	  Given 含必填欄位但 token 為空、沒有允許聊天的設定
//	  When PUT /settings/api/config
//	  Then 回 400，errors 依序列出 chat.token、mcp.token 與 general 的失敗
func Test_Controller_Put_ReturnsFieldErrors_InvalidSettings(t *testing.T) {
	invalid := `{"chat":{"token":"","allowed":{},"group_id":0,"admin_id":0},"mcp":{"token":""},"brain":{},"providers":[],"agents":{}}`

	status, body := sendJSON[dto.ErrorsResponse](t, newTestApp(fakeApplier{}), http.MethodPut, "/settings/api/config", invalid)

	var fields []string
	for _, fieldError := range body.Errors {
		fields = append(fields, fieldError.Field)
	}
	if status != http.StatusBadRequest || body.OK || strings.Join(fields, ",") != "chat.token,mcp.token,general" {
		t.Fatalf("status=%d body=%+v fields=%v", status, body, fields)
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

	putStatus, putBody := sendJSON[dto.OKResponse](t, app, http.MethodPut, "/settings/api/config", validConfigJSON)
	getStatus, getBody := sendJSON[dto.GetConfigResponse](t, app, http.MethodGet, "/settings/api/config", "")

	if putStatus != http.StatusOK || !putBody.OK {
		t.Fatalf("put: status=%d body=%+v", putStatus, putBody)
	}
	hint := getBody.SecretHints["chat.token"]
	if getStatus != http.StatusOK || getBody.Source != "store" || getBody.Config.Chat.Token != "__KEEP__" || hint == nil || *hint != "EFGH" {
		t.Fatalf("get: status=%d body=%+v", getStatus, getBody)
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
			status, body := sendJSON[dto.ApplyResponse](t, newTestApp(testCase.applier), http.MethodPost, "/settings/api/apply", "")

			if status != http.StatusOK || body.OK != testCase.wantOK || (body.Error != "") != testCase.wantError {
				t.Fatalf("status=%d body=%+v", status, body)
			}
		})
	}
}
