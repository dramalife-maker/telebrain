package routers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	"telebrain/application/todo/unit_test/fake"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	miniappctrl "telebrain/controllers/miniapp"
	statusctrl "telebrain/controllers/status"
	todoctrl "telebrain/controllers/todo"
	viewsctrl "telebrain/controllers/views"
	"telebrain/domain/miniapp"
	"telebrain/domain/todo"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

const miniHost = "tb.example.com"

// miniFiles are the embedded files of the tests, rooted at the views directory.
var miniFiles = fstest.MapFS{
	"index.html":         {Data: []byte("<html>console</html>")},
	"mini/index.html":    {Data: []byte("<html>mini</html>")},
	"mini/app.js":        {Data: []byte("mini()")},
	"js/shared/dates.js": {Data: []byte("shared()")},
	"js/app.js":          {Data: []byte("console()")},
	"mini/api/leak.json": {Data: []byte("leak")},
}

// newMiniApp is the second listener over the real console controllers of the todos, and the console itself over the same.
func newMiniApp(t *testing.T) (miniApp, console *fiber.App, token string, todos *fake.Todos) {
	t.Helper()
	todos, publisher := fake.NewTodos(), &fake.Publisher{}
	clock := func() time.Time { return time.Date(2026, 11, 6, 1, 0, 0, 0, time.UTC) }
	controller := todoctrl.NewController(
		todocommand.NewCreateTodo(todos, publisher, clock),
		todocommand.NewUpdateTodo(todos, publisher, clock),
		todoquery.NewListActiveTodos(todos, clock),
		todoquery.NewListCompletedTodos(todos),
		todoquery.NewGetTodo(todos),
		inboxquery.NewTodoAdviceSync(noAdvice{}),
		inboxcommand.NewResumeAdviceSync(noAdvice{}, nil, clock),
	)
	logs := logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now)
	consoleRoutes := routers.NewConsole(nil, statusctrl.NewController(runningProvider{}), nil, controller, nil, nil, nil, nil, nil, nil, nil, viewsctrl.NewController(miniFiles), logs, nil, nil, nil, routers.Extras{}, runningProvider{})
	console = fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	consoleRoutes.Register(console)

	gateway := miniapp.NewGateway("123456:BOT", 42, miniapp.DefaultPolicy())
	issued, err := gateway.IssueFor(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	miniController := miniappctrl.NewController(gateway, miniappctrl.Options{AllowedHost: miniHost})
	miniApp = fiber.New(fiber.Config{ErrorHandler: miniController.ErrorHandler, BodyLimit: miniappctrl.BodyLimit})
	routers.NewMiniApp(consoleRoutes, miniFiles).Register(miniApp, miniController)
	return miniApp, console, issued.Value, todos
}

func send(t *testing.T, app *fiber.App, method, target, host, token string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, target, nil)
	request.Host = host
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// Feature: Mini App 路由白名單
//
//	Scenario: 第二個伺服器的路由恰好是設計表列出的那些
//	  Given 註冊好的第二個伺服器
//	  When 列出它所有路由（不含自動產生的 HEAD 與中介層）
//	  Then 與設計的白名單逐一相同；新增路由而沒改這份清單，這個測試就會失敗
//
// spectra-scenario: telegram-mini-app / Route outside the allowlist does not exist
func Test_MiniApp_RoutesAreExactlyTheAllowlist(t *testing.T) {
	app, _, _, _ := newMiniApp(t)
	want := []string{
		"GET /",
		"GET /mini/*",
		"GET /shared/*",
		"POST /mini/api/session",
		"POST /mini/api/session/refresh",
		"GET /mini/api/calendar",
		"GET /mini/api/todos",
		"GET /mini/api/todos/completed",
		"GET /mini/api/todos/:id",
		"GET /mini/api/todo-types",
		"GET /mini/api/todo-param-defs",
		"POST /mini/api/todos",
		"PATCH /mini/api/todos/:id",
		"GET /mini/api/inbox",
		"GET /mini/api/inbox/advice/:id",
		"GET /mini/api/inbox/advice/:id/images/:message_id",
		"GET /mini/api/inbox/advice/:id/thread",
		"GET /mini/api/inbox/advice/:id/related",
		"POST /mini/api/inbox/advice/:id/accept",
		"POST /mini/api/inbox/advice/:id/dismiss",
		"POST /mini/api/inbox/advice/:id/restore",
		"POST /mini/api/inbox/advice/:id/memo",
		"POST /mini/api/inbox/advice/:id/kind",
		"POST /mini/api/inbox/advice/:id/nudge",
		"POST /mini/api/inbox/advice/:id/tracking",
		"POST /mini/api/inbox/advice/:id/messages",
		"POST /mini/api/inbox/advice/:id/proposal/adopt",
		"POST /mini/api/inbox/advice/:id/proposal/discard",
		"POST /mini/api/inbox/advice/:id/session/reset",
		"POST /mini/api/inbox/advice/:id/send",
		"POST /mini/api/inbox/candidates/:id/accept",
		"POST /mini/api/inbox/candidates/:id/dismiss",
		"POST /mini/api/inbox/candidates/:id/restore",
		"GET /mini/api/memories",
		"GET /mini/api/memories/tags",
	}

	var got []string
	for _, route := range app.GetRoutes(true) {
		if route.Method != http.MethodHead {
			got = append(got, route.Method+" "+route.Path)
		}
	}

	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("routes differ\n got: %s\nwant: %s", strings.Join(got, "\n      "), strings.Join(want, "\n      "))
	}
}

// Feature: Mini App 路由白名單
//
//	Scenario: 白名單內的路由與控制台的同一個處理函式，帶通行證得到同樣的答案
//	  Given 同一份待辦資料、控制台與第二個伺服器
//	  When 各自 GET 待辦列表、單筆與已完成清單
//	  Then 內文相同；沒有通行證是 401
//
// spectra-scenario: telegram-mini-app / Allowed route works with a token
// spectra-scenario: telegram-mini-app / Missing token is refused
func Test_MiniApp_AllowlistedRoutesAnswerLikeTheConsole(t *testing.T) {
	miniApp, console, token, todos := newMiniApp(t)
	completedAt := time.Date(2026, 11, 6, 1, 0, 0, 0, time.UTC)
	todos.Seed(todo.Todo{Title: "寫報告", Status: todo.StatusOpen})
	id := todos.Seed(todo.Todo{Title: "寫完了", Status: todo.StatusDone, CompletedAt: &completedAt})

	for _, path := range []string{"/todos", "/todos/" + strconv.FormatInt(id, 10), "/todos/completed?from=2026-11-06&to=2026-11-06", "/todos/abc"} {
		consoleStatus, consoleBody := send(t, console, http.MethodGet, "/api"+path, "127.0.0.1:8765", "")
		miniStatus, miniBody := send(t, miniApp, http.MethodGet, "/mini/api"+path, miniHost, token)

		if consoleStatus != miniStatus || consoleBody != miniBody {
			t.Errorf("%s: console %d %s, mini %d %s", path, consoleStatus, consoleBody, miniStatus, miniBody)
		}
	}
	if status, _ := send(t, miniApp, http.MethodGet, "/mini/api/todos", miniHost, ""); status != http.StatusUnauthorized {
		t.Errorf("without a token: %d", status)
	}
}

// Feature: 手機 Mini App 的資源網址帶版本
//
//	Scenario: 首頁裡每個本地的 script 與 link 網址都帶 ?v=<編譯版本>，帶版本的檔案照常回 200
//	  Given 內嵌的首頁引用 /mini/* 與 /shared/* 的檔案，版本是 0.20.0+5d936e5c
//	  When GET /，再 GET 帶 ?v= 的各個資源網址
//	  Then 每個本地資源網址都帶 ?v=0.20.0%2B5d936e5c（外部網址不動）；帶 query 的資源回 200 與檔案內容
//
// spectra-scenario: telegram-mini-app / Enabled listener serves only the Mini App
func Test_MiniApp_PageVersionsItsLocalResources(t *testing.T) {
	files := fstest.MapFS{
		"index.html":         {Data: []byte("<html>console</html>")},
		"mini/index.html":    {Data: []byte(`<link rel="stylesheet" href="/mini/mini.css"><script src="https://telegram.org/js/telegram-web-app.js"></script><script src="/shared/dates.js"></script><script src="/mini/app.js"></script>`)},
		"mini/app.js":        {Data: []byte("mini()")},
		"mini/mini.css":      {Data: []byte("body{}")},
		"js/shared/dates.js": {Data: []byte("shared()")},
	}
	console := routers.NewConsole(nil, statusctrl.NewController(runningProvider{}), nil, nil, nil, nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), nil, nil, nil, nil, routers.Extras{}, runningProvider{})
	controller := miniappctrl.NewController(miniapp.NewGateway("123456:BOT", 42, miniapp.DefaultPolicy()), miniappctrl.Options{AllowedHost: miniHost})
	app := fiber.New(fiber.Config{ErrorHandler: controller.ErrorHandler})
	routers.NewMiniApp(console, files).WithVersion("0.20.0+5d936e5c").Register(app, controller)

	status, page := send(t, app, http.MethodGet, "/", miniHost, "")

	want := `<link rel="stylesheet" href="/mini/mini.css?v=0.20.0%2B5d936e5c"><script src="https://telegram.org/js/telegram-web-app.js"></script><script src="/shared/dates.js?v=0.20.0%2B5d936e5c"></script><script src="/mini/app.js?v=0.20.0%2B5d936e5c"></script>`
	if status != http.StatusOK || page != want {
		t.Fatalf("page: %d %s", status, page)
	}
	for target, content := range map[string]string{"/mini/app.js?v=0.20.0%2B5d936e5c": "mini()", "/mini/mini.css?v=0.20.0%2B5d936e5c": "body{}", "/shared/dates.js?v=0.20.0%2B5d936e5c": "shared()"} {
		if status, body := send(t, app, http.MethodGet, target, miniHost, ""); status != http.StatusOK || body != content {
			t.Errorf("%s: %d %q", target, status, body)
		}
	}
}

// Feature: 第二個伺服器只提供 Mini App
//
//	Scenario: 首頁、/mini/*、/shared/* 是靜態檔，控制台的路徑都是 404
//	  Given 內嵌的控制台與 Mini App 檔案
//	  When GET /、/mini/app.js、/shared/dates.js，與 /api/settings、/settings、/static/js/app.js、/mini/api/leak.json、/index.html
//	  Then 前三者 200 且內容是 Mini App 的檔案；其餘 404 且不洩漏控制台內容
//
// spectra-scenario: telegram-mini-app / Enabled listener serves only the Mini App
func Test_MiniApp_ServesOnlyTheMiniAppFiles(t *testing.T) {
	app, _, token, _ := newMiniApp(t)

	for target, want := range map[string]string{"/": "<html>mini</html>", "/mini/app.js": "mini()", "/shared/dates.js": "shared()"} {
		status, body := send(t, app, http.MethodGet, target, miniHost, "")

		if status != http.StatusOK || body != want {
			t.Errorf("%s: %d %q", target, status, body)
		}
	}
	for _, target := range []string{"/api/settings", "/settings", "/settings/api/config", "/static/js/app.js", "/mini/api/leak.json", "/mini/../index.html", "/index.html", "/mcp", "/mini/missing.js"} {
		status, body := send(t, app, http.MethodGet, target, miniHost, token)

		if status != http.StatusNotFound || strings.Contains(body, "console") || strings.Contains(body, "leak") {
			t.Errorf("%s: %d %q", target, status, body)
		}
	}
	var decoded struct{ OK bool }
	_, body := send(t, app, http.MethodGet, "/api/settings", miniHost, "")
	if err := json.Unmarshal([]byte(body), &decoded); err != nil || decoded.OK {
		t.Errorf("404 body %q", body)
	}
}
