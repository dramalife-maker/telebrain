package routers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	logsctrl "telebrain/controllers/logs"
	statusctrl "telebrain/controllers/status"
	viewsctrl "telebrain/controllers/views"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

type fixedProvider struct{}

func (fixedProvider) Snapshot() runtimedomain.Snapshot { return runtimedomain.Snapshot{} }

func newConsoleApp() *fiber.App {
	files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}, "js/app.js": {Data: []byte("run()")}}
	app := fiber.New()
	routers.NewConsole(nil, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now), fixedProvider{}).Register(app)
	return app
}

// Feature: 控制台前端路由
//
//	Scenario: 頁面與靜態檔只接受同源請求
//	  Given 內嵌的 index.html 與 js/app.js
//	  When 以 loopback Host 請求 /、/settings、/static/js/app.js，再以外部 Origin 請求 /static/js/app.js
//	  Then loopback 請求 200；外部 Origin 403
func Test_Console_ServesViews_SameOriginOnly(t *testing.T) {
	tests := []struct {
		name       string
		target     string
		origin     string
		wantStatus int
	}{
		{name: "root", target: "/", wantStatus: http.StatusOK},
		{name: "settings", target: "/settings", wantStatus: http.StatusOK},
		{name: "asset", target: "/static/js/app.js", wantStatus: http.StatusOK},
		{name: "cross origin asset", target: "/static/js/app.js", origin: "http://evil.com", wantStatus: http.StatusForbidden},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, testCase.target, nil)
			request.Host = "127.0.0.1:8765"
			if testCase.origin != "" {
				request.Header.Set("Origin", testCase.origin)
			}

			response, err := newConsoleApp().Test(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()

			if response.StatusCode != testCase.wantStatus {
				t.Fatalf("status = %d, want %d", response.StatusCode, testCase.wantStatus)
			}
		})
	}
}

// Feature: 紀錄 API 路由
//
//	Scenario: /api/logs 只接受同源請求並回紀錄說明（go-desktop-shell: Tray-mode logs and failures）
//	  Given 沒有日誌目錄的控制台
//	  When 以 loopback Host 請求 /api/logs，再以外部 Origin 請求
//	  Then 前者 200 且 source 為 none；後者 403
func Test_Console_Logs_Route(t *testing.T) {
	local := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	local.Host = "127.0.0.1:8765"
	foreign := httptest.NewRequest(http.MethodGet, "/api/logs", nil)
	foreign.Host = "127.0.0.1:8765"
	foreign.Header.Set("Origin", "http://evil.com")

	localResponse, localErr := newConsoleApp().Test(local)
	foreignResponse, foreignErr := newConsoleApp().Test(foreign)
	if localErr != nil || foreignErr != nil {
		t.Fatal(localErr, foreignErr)
	}
	defer localResponse.Body.Close()
	defer foreignResponse.Body.Close()
	body, _ := io.ReadAll(localResponse.Body)

	if localResponse.StatusCode != http.StatusOK || !strings.Contains(string(body), `"source":"none"`) || foreignResponse.StatusCode != http.StatusForbidden {
		t.Fatalf("local %d %s, foreign %d", localResponse.StatusCode, body, foreignResponse.StatusCode)
	}
}
