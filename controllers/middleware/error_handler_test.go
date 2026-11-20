package middleware_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"telebrain/controllers/middleware"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

type errorBody struct {
	OK     bool `json:"ok"`
	Errors []struct {
		Field   string `json:"field"`
		Message string `json:"message"`
	} `json:"errors"`
}

// Feature: 錯誤處理
//
//	Scenario: handler 回傳的錯誤統一轉成 {ok:false, errors:[general]}（go-runtime-skeleton: Settings save validation parity）
//	  Given 回傳 typed error、fiber.Error 或一般錯誤的 handler
//	  When 請求該路由
//	  Then 狀態碼取自錯誤（一般錯誤為 500），errors 第一筆欄位為 general 並帶錯誤訊息
func Test_ErrorHandler_FormatsHandlerErrors_Table(t *testing.T) {
	tests := []struct {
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
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			app.Get("/fail", func(fiber.Ctx) error { return testCase.err })

			response, err := app.Test(httptest.NewRequest(http.MethodGet, "/fail", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			content, _ := io.ReadAll(response.Body)
			var body errorBody
			if err := json.Unmarshal(content, &body); err != nil {
				t.Fatalf("decode %q: %v", content, err)
			}

			if response.StatusCode != testCase.wantStatus || body.OK || len(body.Errors) != 1 ||
				body.Errors[0].Field != "general" || body.Errors[0].Message != testCase.wantMessage {
				t.Fatalf("status=%d body=%s", response.StatusCode, content)
			}
		})
	}
}
