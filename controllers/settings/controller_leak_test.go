package settings_test

import (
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
	statusctrl "telebrain/controllers/status"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

// Feature: 設定 API
//
//	Scenario: 寫入設定失敗時回固定訊息，內部錯誤文字不進回應；讀取失敗與 Rust 版一樣回首次設定範本（go-gate-parity-fixes: API errors do not expose internal error text）
//	  Given 儲存層讀取與寫入都失敗並帶內部文字「disk is gone」
//	  When GET 與 PUT /settings/api/config
//	  Then GET 回 200 的 template 與「設定讀不到」說明；PUT 回 500，errors 只有一筆 general「寫入設定失敗」；兩者回應都不含「disk」
func Test_Controller_StoreFailure_ShowsFixedMessage_Table(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "get", method: http.MethodGet, wantStatus: http.StatusOK, wantBody: `"source":"template","notice":"設定讀不到，填好後按儲存會建立新的設定"`},
		{name: "put", method: http.MethodPut, body: validConfigJSON, wantStatus: http.StatusInternalServerError, wantBody: `{"ok":false,"errors":[{"field":"general","message":"寫入設定失敗"}]}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			repository := &memoryRepository{loadErr: errors.New("disk is gone"), saveErr: errors.New("disk is gone")}
			controller := settingsctrl.NewController(
				query.NewGetConfig(repository),
				command.NewSaveConfig(repository, fakeRuntime{}),
				command.NewApplyConfig(fakeApplier{}),
				nil,
			)
			app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
			routers.NewConsole(controller, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, routers.Extras{}, fixedProvider{}).Register(app)
			request := httptest.NewRequest(testCase.method, "/settings/api/config", strings.NewReader(testCase.body))
			request.Host = "127.0.0.1:8765"
			request.Header.Set("Content-Type", "application/json")

			response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			content, _ := io.ReadAll(response.Body)
			body := string(content)

			if response.StatusCode != testCase.wantStatus || !strings.Contains(body, testCase.wantBody) || strings.Contains(body, "disk") {
				t.Fatalf("status = %d body = %s", response.StatusCode, body)
			}
		})
	}
}
