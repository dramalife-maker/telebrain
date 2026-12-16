package routers_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/todosync/command"
	"telebrain/application/todosync/query"
	"telebrain/application/todosync/unit_test/fake"
	logsctrl "telebrain/controllers/logs"
	"telebrain/controllers/middleware"
	statusctrl "telebrain/controllers/status"
	todosyncctrl "telebrain/controllers/todosync"
	viewsctrl "telebrain/controllers/views"
	todosyncdomain "telebrain/domain/todosync"
	"telebrain/routers"

	"github.com/gofiber/fiber/v3"
)

type syncSwitch struct {
	enabled bool
	err     error
}

func (feature syncSwitch) Enabled(context.Context) (bool, error) { return feature.enabled, feature.err }

type countedTrigger struct{ triggered int }

func (trigger *countedTrigger) Trigger() error  { trigger.triggered++; return nil }
func (trigger *countedTrigger) IsRunning() bool { return false }

type syncConsole struct {
	app     *fiber.App
	store   *fake.Connectors
	trigger *countedTrigger
}

// newSyncConsole is the real console routes over an in-memory sync store holding one connector, in running mode.
func newSyncConsole(t *testing.T, feature todosyncdomain.FeatureSwitch) syncConsole {
	t.Helper()
	store, remote, todos, publisher, trigger := fake.NewConnectors(), &fake.Remote{}, todofake.NewTodos(), &todofake.Publisher{}, &countedTrigger{}
	links, options, refresher := &fake.Links{}, &fake.Options{}, &fake.Refresher{}
	if _, err := store.Add(t.Context(), todosyncdomain.Connector{Name: "Notion", URL: "http://notion.example/mcp", CreateTool: "create_task", IDPath: "id"}); err != nil {
		t.Fatal(err)
	}
	controller := todosyncctrl.NewController(
		query.NewListConnectors(store, options), command.NewCreateConnector(store, publisher, refresher), command.NewUpdateConnector(store, publisher, refresher), command.NewDeleteConnector(store, publisher),
		query.NewProbeTools(store, remote), query.NewListConnectorTools(store, remote), query.NewPreviewConnector(store, todos), query.NewTestPush(store, remote),
		query.NewGetSettings(store), command.NewSaveSettings(store, publisher), query.NewGetStatus(store, links, trigger), trigger,
		query.NewSuggestConnector(query.NewProbeTools(store, remote), nil),
		command.NewRefreshParamOptions(store, refresher, options, publisher), query.NewPreviewOptions(store, remote),
	)
	files := fstest.MapFS{"index.html": {Data: []byte("<html></html>")}}
	logs := logsctrl.NewController(filepath.Join(os.TempDir(), "telebrain-no-such-logs"), time.Now)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	routers.NewConsole(nil, statusctrl.NewController(runningProvider{}), nil, nil, nil, controller, nil, nil, nil, nil, nil, viewsctrl.NewController(files), logs, nil, nil, nil, routers.Extras{SyncSwitch: feature}, runningProvider{}).Register(app)
	return syncConsole{app: app, store: store, trigger: trigger}
}

func (console syncConsole) send(t *testing.T, method, target, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	request.Host = "127.0.0.1:8765"
	request.Header.Set("Content-Type", "application/json")
	response, err := console.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// Feature: 外部同步總開關
//
//	Scenario: 開關關著時兩個路由群組的每條路由都回 409，不改資料、不觸發同步（todo-sync-feature-toggle: Disabled sync API is refused）
//	  Given 開關關閉（或沒有提供開關），存著一個連接器
//	  When 逐一呼叫 /api/todo-connectors 與 /api/todo-sync 的路由
//	  Then 每個回應是 409 {"ok":false,"error":"外部同步未開啟"}；連接器還是原來那一個；沒有觸發同步
//
// spectra-scenario: todo-sync-feature-toggle / Manual run refused
func Test_Console_Sync_RefusesEveryRouteWhileOff(t *testing.T) {
	routes := []struct{ method, target, body string }{
		{http.MethodGet, "/api/todo-connectors", ""},
		{http.MethodPost, "/api/todo-connectors", `{"name":"x","url":"http://x.example/mcp"}`},
		{http.MethodPost, "/api/todo-connectors/tools", `{"url":"http://x.example/mcp"}`},
		{http.MethodPost, "/api/todo-connectors/options-preview", `{}`},
		{http.MethodPost, "/api/todo-connectors/suggest", `{}`},
		{http.MethodPatch, "/api/todo-connectors/1", `{"name":"改名"}`},
		{http.MethodDelete, "/api/todo-connectors/1", ""},
		{http.MethodPost, "/api/todo-connectors/1/tools", ""},
		{http.MethodPost, "/api/todo-connectors/1/preview", ""},
		{http.MethodPost, "/api/todo-connectors/1/test-push", ""},
		{http.MethodPost, "/api/todo-connectors/1/params/project/refresh-options", ""},
		{http.MethodGet, "/api/todo-sync/settings", ""},
		{http.MethodPatch, "/api/todo-sync/settings", `{"interval_hours":5}`},
		{http.MethodGet, "/api/todo-sync/status", ""},
		{http.MethodPost, "/api/todo-sync/run", ""},
	}
	for name, feature := range map[string]todosyncdomain.FeatureSwitch{"off": syncSwitch{}, "no switch": nil} {
		t.Run(name, func(t *testing.T) {
			console := newSyncConsole(t, feature)
			for _, route := range routes {
				status, body := console.send(t, route.method, route.target, route.body)

				if status != http.StatusConflict || body != `{"ok":false,"error":"外部同步未開啟"}` {
					t.Errorf("%s %s: %d %s", route.method, route.target, status, body)
				}
			}
			connectors, err := console.store.List(t.Context())
			settings, settingsErr := console.store.Settings(t.Context())
			if err != nil || settingsErr != nil || len(connectors) != 1 || connectors[0].Name != "Notion" || settings.IntervalHours == 5 || console.trigger.triggered != 0 {
				t.Fatalf("connectors %+v, settings %+v, triggered %d (errors %v %v)", connectors, settings, console.trigger.triggered, err, settingsErr)
			}
		})
	}
}

// Feature: 外部同步總開關
//
//	Scenario: 開關開著時 API 照常（todo-sync-feature-toggle: Disabled sync API is refused）
//	  Given 開關開啟，存著一個連接器
//	  When 列出連接器、手動同步
//	  Then 列表回 200 含該連接器；手動同步觸發一次
//
// spectra-scenario: todo-sync-feature-toggle / Enabled API works
func Test_Console_Sync_WorksWhileOn(t *testing.T) {
	console := newSyncConsole(t, syncSwitch{enabled: true})

	listStatus, list := console.send(t, http.MethodGet, "/api/todo-connectors", "")
	runStatus, run := console.send(t, http.MethodPost, "/api/todo-sync/run", "")

	if listStatus != http.StatusOK || !strings.Contains(list, `"name":"Notion"`) {
		t.Fatalf("list: %d %s", listStatus, list)
	}
	if runStatus >= 300 || console.trigger.triggered != 1 {
		t.Fatalf("run: %d %s, triggered %d", runStatus, run, console.trigger.triggered)
	}
}

// Feature: 外部同步總開關
//
//	Scenario: 讀不到開關時 API 回 503，不執行（todo-sync-feature-toggle: Disabled sync API is refused）
//	  Given 讀開關回錯誤
//	  When 手動同步
//	  Then 回 503；沒有觸發同步
func Test_Console_Sync_AnswersUnavailableWhenTheSwitchCannotBeRead(t *testing.T) {
	console := newSyncConsole(t, syncSwitch{enabled: true, err: errors.New("database is locked")})

	status, body := console.send(t, http.MethodPost, "/api/todo-sync/run", "")

	if status != http.StatusServiceUnavailable || console.trigger.triggered != 0 || strings.Contains(body, "locked") {
		t.Fatalf("%d %s, triggered %d", status, body, console.trigger.triggered)
	}
}
