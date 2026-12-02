package routers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	todocommand "telebrain/application/todo/command"
	todoquery "telebrain/application/todo/query"
	"telebrain/application/todo/unit_test/fake"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	statusctrl "telebrain/controllers/status"
	todoctrl "telebrain/controllers/todo"
	viewsctrl "telebrain/controllers/views"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/domain/todo"
	"telebrain/entity"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

type runningProvider struct{}

func (runningProvider) Snapshot() runtimedomain.Snapshot {
	return runtimedomain.Snapshot{Mode: entity.ModeRunning}
}

// newTodoConsole is the real console routes over an in-memory todo store, in running mode.
func newTodoConsole(t *testing.T) (*fiber.App, *fake.Todos) {
	t.Helper()
	todos, publisher := fake.NewTodos(), &fake.Publisher{}
	clock := func() time.Time { return time.Date(2026, 11, 6, 1, 0, 0, 0, time.UTC) }
	controller := todoctrl.NewController(
		todocommand.NewCreateTodo(todos, publisher, clock),
		todocommand.NewUpdateTodo(todos, publisher, clock),
		todoquery.NewListActiveTodos(todos, clock),
		todoquery.NewListCompletedTodos(todos),
		todoquery.NewGetTodo(todos),
	)
	files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	logs := logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	routers.NewConsole(nil, statusctrl.NewController(runningProvider{}), nil, controller, nil, nil, nil, nil, nil, nil, nil, viewsctrl.NewController(files), logs, nil, nil, nil, routers.Extras{}, runningProvider{}).Register(app)
	return app, todos
}

func getJSON(t *testing.T, app *fiber.App, target string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, target, nil)
	request.Host = "127.0.0.1:8765"
	response, err := app.Test(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(body)
}

// Feature: 待辦 API 路由順序
//
//	Scenario: 已完成清單的路由不被單筆查詢攔截（daily-planning: Completed list route is not taken by the detail route）
//	  Given 執行中的控制台路由與一筆今天完成的待辦
//	  When GET /api/todos/completed?from&to、GET /api/todos/abc、GET /api/todos/{id}
//	  Then 第一個回 200 與完成清單；第二個回 400「id 須為整數」；第三個回 200 與該待辦
//
// spectra-scenario: daily-planning / Completed list route is not taken by the detail route
func Test_Console_Todos_CompletedRouteComesBeforeTheDetailRoute(t *testing.T) {
	app, todos := newTodoConsole(t)
	completedAt := time.Date(2026, 11, 6, 1, 0, 0, 0, time.UTC)
	id := todos.Seed(todo.Todo{Title: "寫完了", Status: todo.StatusDone, CompletedAt: &completedAt})

	completedStatus, completed := getJSON(t, app, "/api/todos/completed?from=2026-11-06&to=2026-11-06")
	invalidStatus, invalid := getJSON(t, app, "/api/todos/abc")
	detailStatus, detail := getJSON(t, app, "/api/todos/"+strconv.FormatInt(id, 10))

	if completedStatus != http.StatusOK || !strings.Contains(completed, `"title":"寫完了"`) || strings.Contains(completed, `"todo":`) {
		t.Fatalf("completed: %d %s", completedStatus, completed)
	}
	if invalidStatus != http.StatusBadRequest || invalid != `{"ok":false,"error":"id 須為整數"}` {
		t.Fatalf("invalid id: %d %s", invalidStatus, invalid)
	}
	if detailStatus != http.StatusOK || !strings.Contains(detail, `"todo":{"id":1,"title":"寫完了"`) {
		t.Fatalf("detail: %d %s", detailStatus, detail)
	}
}
