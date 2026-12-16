package views_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	viewsctrl "telebrain/controllers/views"

	"github.com/gofiber/fiber/v3"
)

func newApp() *fiber.App {
	files := fstest.MapFS{
		"index.html":     {Data: []byte("<html>console</html>")},
		"css/tokens.css": {Data: []byte("body{}")},
		"js/app.js":      {Data: []byte("run()")},
	}
	controller := viewsctrl.NewController(files)
	app := fiber.New()
	app.Get("/", controller.Page)
	app.Get("/settings", controller.Page)
	app.Get("/static/*", controller.Asset)
	return app
}

type reply struct {
	StatusCode int
	Header     http.Header
}

func get(t *testing.T, app *fiber.App, target string) (reply, string) {
	t.Helper()
	response, err := app.Test(httptest.NewRequest(http.MethodGet, target, nil), fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return reply{StatusCode: response.StatusCode, Header: response.Header}, string(body)
}

// Feature: 控制台前端
//
//	Scenario: / 與 /settings 回傳入口頁
//	  Given 內嵌的 index.html
//	  When GET / 與 GET /settings
//	  Then 200、HTML 內容與 Cache-Control: no-cache
func Test_Page_ServesIndex_Table(t *testing.T) {
	for _, target := range []string{"/", "/settings"} {
		t.Run(target, func(t *testing.T) {
			response, body := get(t, newApp(), target)

			if response.StatusCode != http.StatusOK || body != "<html>console</html>" ||
				!strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") || response.Header.Get("Cache-Control") != "no-cache" {
				t.Fatalf("status %d type %q cache %q body %q", response.StatusCode, response.Header.Get("Content-Type"), response.Header.Get("Cache-Control"), body)
			}
		})
	}
}

// Feature: 控制台前端
//
//	Scenario: /static/* 回傳內嵌檔案，找不到與路徑穿越回 404
//	  Given 內嵌的 js/app.js 與 css/tokens.css
//	  When GET /static/ 下的各種路徑
//	  Then 存在的檔案 200 帶對應 Content-Type 與 no-cache；不存在、目錄、含 .. 或反斜線的路徑一律 404 且不洩漏內容
func Test_Asset_Table(t *testing.T) {
	tests := []struct {
		name          string
		target        string
		wantStatus    int
		wantType      string
		wantBody      string
		wantNoLeaked  string
		routerRejects bool
	}{
		{name: "javascript", target: "/static/js/app.js", wantStatus: 200, wantType: "javascript", wantBody: "run()"},
		{name: "css", target: "/static/css/tokens.css", wantStatus: 200, wantType: "text/css", wantBody: "body{}"},
		{name: "missing", target: "/static/nope.js", wantStatus: 404},
		{name: "directory", target: "/static/js", wantStatus: 404},
		{name: "dot dot", target: "/static/../index.html", wantStatus: 404, wantNoLeaked: "console", routerRejects: true},
		{name: "encoded dot dot", target: "/static/%2e%2e/index.html", wantStatus: 404, wantNoLeaked: "console", routerRejects: true},
		{name: "backslash", target: "/static/js%5Capp.js", wantStatus: 404, wantNoLeaked: "run()"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			response, body := get(t, newApp(), testCase.target)

			if response.StatusCode != testCase.wantStatus || (!testCase.routerRejects && response.Header.Get("Cache-Control") != "no-cache") {
				t.Fatalf("status %d cache %q", response.StatusCode, response.Header.Get("Cache-Control"))
			}
			if testCase.wantStatus == 200 && (!strings.Contains(response.Header.Get("Content-Type"), testCase.wantType) || body != testCase.wantBody) {
				t.Fatalf("type %q body %q", response.Header.Get("Content-Type"), body)
			}
			if testCase.wantNoLeaked != "" && strings.Contains(body, testCase.wantNoLeaked) {
				t.Fatalf("leaked %q", body)
			}
		})
	}
}
