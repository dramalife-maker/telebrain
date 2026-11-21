package routers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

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
	routers.NewConsole(nil, statusctrl.NewController(fixedProvider{}), nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), fixedProvider{}).Register(app)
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
