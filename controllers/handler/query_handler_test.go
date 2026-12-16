package handler_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"

	"github.com/gofiber/fiber/v3"
)

type sampleQuery struct {
	From string `query:"from"`
	To   string `query:"to"`
}

// Feature: 查詢參數處理
//
//	Scenario: query 綁定成 struct 後交給 handler 並回 JSON
//	  Given 以 QueryHandler 包裝、接收 sampleQuery 的 handler
//	  When GET 帶 from、to
//	  Then handler 收到綁定後的 struct，狀態 200 與 JSON 本文
func Test_QueryHandler_PassesBoundQuery_ValidQuery(t *testing.T) {
	var got sampleQuery
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/sample", handler.QueryHandler(func(req *handler.QueryRequest[sampleQuery]) (sampleBody, error) {
		got = req.Query
		return sampleBody{Name: req.Query.From, Age: 1}, nil
	}))

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/sample?from=2026-11-06&to=2026-11-07", nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)

	var body sampleBody
	if err := json.Unmarshal(content, &body); err != nil {
		t.Fatalf("decode %q: %v", content, err)
	}
	if response.StatusCode != http.StatusOK || got != (sampleQuery{From: "2026-11-06", To: "2026-11-07"}) || body != (sampleBody{Name: "2026-11-06", Age: 1}) {
		t.Fatalf("status=%d got=%+v body=%s", response.StatusCode, got, content)
	}
}

// Feature: 查詢參數處理
//
//	Scenario: 只接受 struct 型別
//	  Given 型別參數不是 struct
//	  When 建立 QueryHandler
//	  Then 在建立時就 panic，指出型別
func Test_QueryHandler_Panics_NonStructType_Table(t *testing.T) {
	tests := []struct {
		name  string
		build func()
	}{
		{name: "string", build: func() {
			handler.QueryHandler(func(*handler.QueryRequest[string]) (sampleBody, error) { return sampleBody{}, nil })
		}},
		{name: "map", build: func() {
			handler.QueryHandler(func(*handler.QueryRequest[map[string]any]) (sampleBody, error) { return sampleBody{}, nil })
		}},
		{name: "pointer", build: func() {
			handler.QueryHandler(func(*handler.QueryRequest[*sampleQuery]) (sampleBody, error) { return sampleBody{}, nil })
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("QueryHandler did not panic")
				}
			}()

			testCase.build()
		})
	}
}
