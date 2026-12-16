package middleware_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/middleware"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// listErrorBody is the error body of the settings API.
type listErrorBody struct {
	OK     bool `json:"ok"`
	Errors []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"errors"`
}

// singleErrorBody is the error body of the other console APIs.
type singleErrorBody struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

func getFailure(t *testing.T, path string, failure error) (int, []byte) {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get(path, func(fiber.Ctx) error { return failure })
	response, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, content
}

var errorCases = []struct {
	name        string
	err         error
	wantStatus  int
	wantMessage string
}{
	{
		name:        "typed error keeps its status and message",
		err:         errorpkg.ErrInvalidParameter.Err().WithMessage("bad port"),
		wantStatus:  http.StatusBadRequest,
		wantMessage: "bad port",
	},
	{
		name:        "typed error without message falls back to the code text",
		err:         errorpkg.ErrNotFound.Err(),
		wantStatus:  http.StatusNotFound,
		wantMessage: "resource not found",
	},
	{
		name:        "service unavailable",
		err:         errorpkg.ErrServiceUnavailable.Err().WithMessage("busy"),
		wantStatus:  http.StatusServiceUnavailable,
		wantMessage: "busy",
	},
	{
		name:        "fiber error keeps its status",
		err:         fiber.NewError(http.StatusMethodNotAllowed, "nope"),
		wantStatus:  http.StatusMethodNotAllowed,
		wantMessage: "nope",
	},
	{
		name:        "plain error becomes 500",
		err:         errors.New("boom"),
		wantStatus:  http.StatusInternalServerError,
		wantMessage: "boom",
	},
}

// Feature: 錯誤處理
//
//	Scenario: 設定 API 的錯誤是 {ok:false, errors:[general]}（go-runtime-skeleton: Settings save validation parity）
//	  Given /settings/api 下回傳 typed error、fiber.Error 或一般錯誤的 handler
//	  When 請求該路由
//	  Then 狀態碼取自錯誤（一般錯誤為 500），errors 第一筆欄位為 general 並帶錯誤訊息
func Test_ErrorHandler_FormatsSettingsErrors_Table(t *testing.T) {
	for _, testCase := range errorCases {
		t.Run(testCase.name, func(t *testing.T) {
			status, content := getFailure(t, "/settings/api/fail", testCase.err)

			var body listErrorBody
			if err := json.Unmarshal(content, &body); err != nil {
				t.Fatalf("decode %q: %v", content, err)
			}
			if status != testCase.wantStatus || body.OK || len(body.Errors) != 1 ||
				body.Errors[0].Field != "general" || body.Errors[0].Message != testCase.wantMessage {
				t.Fatalf("status=%d body=%s", status, content)
			}
		})
	}
}

// Feature: 錯誤處理
//
//	Scenario: 其他控制台 API 的錯誤是 {ok:false, error}（go-todos-mcp-events: Todo and todo type API parity）
//	  Given /api 下回傳各種錯誤的 handler
//	  When 請求該路由
//	  Then 狀態碼取自錯誤，error 為錯誤訊息
func Test_ErrorHandler_FormatsConsoleErrors_Table(t *testing.T) {
	for _, testCase := range errorCases {
		t.Run(testCase.name, func(t *testing.T) {
			status, content := getFailure(t, "/api/fail", testCase.err)

			var body singleErrorBody
			if err := json.Unmarshal(content, &body); err != nil {
				t.Fatalf("decode %q: %v", content, err)
			}
			if status != testCase.wantStatus || body.OK || body.Error != testCase.wantMessage {
				t.Fatalf("status=%d body=%s", status, content)
			}
		})
	}
}
