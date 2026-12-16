package handler_test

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

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

type sampleBody struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func newApp(route fiber.Handler) *fiber.App {
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Post("/sample", route)
	return app
}

func post(t *testing.T, app *fiber.App, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/sample", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 請求本文處理
//
//	Scenario: 本文解碼成 struct 後交給 handler（go-runtime-skeleton: Settings save validation parity）
//	  Given 以 BodyHandler 包裝、接收 sampleBody 的 handler
//	  When POST 合法 JSON
//	  Then handler 收到解碼後的 struct
func Test_BodyHandler_PassesDecodedBody_ValidJSON(t *testing.T) {
	var got sampleBody
	app := newApp(handler.BodyHandler(func(req *handler.BodyRequest[sampleBody]) error {
		got = req.Body
		return req.Ctx.SendStatus(http.StatusNoContent)
	}))

	status, _ := post(t, app, `{"name":"ada","age":36}`)

	if status != http.StatusNoContent || got != (sampleBody{Name: "ada", Age: 36}) {
		t.Fatalf("status=%d got=%+v", status, got)
	}
}

// Feature: 請求本文處理
//
//	Scenario: 本文無法解碼時回 400 並帶前綴訊息
//	  Given 帶 WithUnmarshalMessage("內容無法解析") 的 BodyHandler
//	  When POST 不合法的 JSON
//	  Then 狀態 400，錯誤訊息以前綴開頭，且不呼叫 handler
func Test_BodyHandler_ReturnsUnmarshalError_InvalidJSON(t *testing.T) {
	called := false
	app := newApp(handler.BodyHandler(func(*handler.BodyRequest[sampleBody]) error {
		called = true
		return nil
	}, handler.WithUnmarshalMessage("內容無法解析")))

	status, content := post(t, app, `{`)

	var body struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(content), &body); err != nil {
		t.Fatalf("decode %q: %v", content, err)
	}
	if status != http.StatusBadRequest || called || !strings.HasPrefix(body.Error, "內容無法解析：") {
		t.Fatalf("status=%d called=%v body=%s", status, called, content)
	}
}

// Feature: 請求本文處理
//
//	Scenario: 只接受 struct 型別
//	  Given 型別參數不是 struct
//	  When 建立 BodyHandler
//	  Then 在建立時就 panic，指出型別
func Test_BodyHandler_Panics_NonStructType_Table(t *testing.T) {
	tests := []struct {
		name  string
		build func()
	}{
		{name: "string", build: func() { handler.BodyHandler(func(*handler.BodyRequest[string]) error { return nil }) }},
		{name: "map", build: func() { handler.BodyHandler(func(*handler.BodyRequest[map[string]any]) error { return nil }) }},
		{name: "pointer", build: func() { handler.BodyHandler(func(*handler.BodyRequest[*sampleBody]) error { return nil }) }},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("BodyHandler did not panic")
				}
			}()

			testCase.build()
		})
	}
}

// Feature: 回應處理
//
//	Scenario: 回傳 (response, error) 的 handler（go-runtime-skeleton: Setup mode and settings API）
//	  Given 以 ResponseHandler 包裝的 handler，成功時回 sampleBody，失敗時回 typed error
//	  When 請求成功與失敗的路由
//	  Then 成功時回 200 與 JSON 本文；失敗時交給 ErrorHandler 以錯誤的狀態碼回應
func Test_ResponseHandler_WritesResponseOrError_Table(t *testing.T) {
	tests := []struct {
		name       string
		result     func(*handler.EmptyRequest) (sampleBody, error)
		wantStatus int
		wantBody   sampleBody
	}{
		{
			name:       "success writes the response as JSON",
			result:     func(*handler.EmptyRequest) (sampleBody, error) { return sampleBody{Name: "ada", Age: 36}, nil },
			wantStatus: http.StatusOK,
			wantBody:   sampleBody{Name: "ada", Age: 36},
		},
		{
			name:       "error is handled by the error handler",
			result:     func(*handler.EmptyRequest) (sampleBody, error) { return sampleBody{}, errorpkg.ErrNotFound.Err() },
			wantStatus: http.StatusNotFound,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			app.Get("/sample", handler.ResponseHandler(testCase.result))

			response, err := app.Test(httptest.NewRequest(http.MethodGet, "/sample", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			content, _ := io.ReadAll(response.Body)

			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, body %s", response.StatusCode, content)
			}
			if testCase.wantStatus == http.StatusOK {
				var got sampleBody
				if err := json.Unmarshal(content, &got); err != nil || got != testCase.wantBody {
					t.Fatalf("body = %s (%v)", content, err)
				}
			}
		})
	}
}
