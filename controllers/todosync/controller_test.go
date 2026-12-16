package todosync_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	todofake "telebrain/application/todo/unit_test/fake"
	"telebrain/application/todosync/command"
	"telebrain/application/todosync/query"
	"telebrain/application/todosync/unit_test/fake"
	"telebrain/controllers/handler"
	"telebrain/controllers/middleware"
	todosyncctrl "telebrain/controllers/todosync"
	"telebrain/domain/todosync"

	"github.com/gofiber/fiber/v3"
)

type stubTrigger struct {
	err     error
	running bool
}

func (trigger *stubTrigger) Trigger() error  { return trigger.err }
func (trigger *stubTrigger) IsRunning() bool { return trigger.running }

// scriptedSuggester answers every analysis with the same text, or fails; it remembers how often it was asked.
type scriptedSuggester struct {
	answer string
	// later, when set, answers every analysis after the first.
	later   string
	failure error
	asked   int
}

func (fake *scriptedSuggester) Suggest(context.Context, string) (string, error) {
	fake.asked++
	if fake.asked > 1 && fake.later != "" {
		return fake.later, fake.failure
	}
	return fake.answer, fake.failure
}

type harness struct {
	app       *fiber.App
	store     *fake.Connectors
	remote    *fake.Remote
	todos     *todofake.Todos
	publisher *todofake.Publisher
	trigger   *stubTrigger
	suggester *scriptedSuggester
	options   *fake.Options
	refresher *fake.Refresher
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	store, remote, todos, publisher, trigger, suggester := fake.NewConnectors(), &fake.Remote{}, todofake.NewTodos(), &todofake.Publisher{}, &stubTrigger{}, &scriptedSuggester{}
	links, options, refresher := &fake.Links{}, &fake.Options{}, &fake.Refresher{}
	controller := todosyncctrl.NewController(
		query.NewListConnectors(store, options), command.NewCreateConnector(store, publisher, refresher), command.NewUpdateConnector(store, publisher, refresher), command.NewDeleteConnector(store, publisher),
		query.NewProbeTools(store, remote), query.NewListConnectorTools(store, remote), query.NewPreviewConnector(store, todos), query.NewTestPush(store, remote),
		query.NewGetSettings(store), command.NewSaveSettings(store, publisher), query.NewGetStatus(store, links, trigger), trigger,
		query.NewSuggestConnector(query.NewProbeTools(store, remote), suggester),
		command.NewRefreshParamOptions(store, refresher, options, publisher), query.NewPreviewOptions(store, remote),
	)
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/todo-connectors", handler.EmptyHandler(controller.List))
	app.Post("/api/todo-connectors", handler.BodyHandler(controller.Create, handler.WithUnmarshalMessage("請求無法解析")))
	app.Post("/api/todo-connectors/tools", handler.BodyHandler(controller.ProbeTools, handler.WithUnmarshalMessage("請求無法解析")))
	app.Post("/api/todo-connectors/options-preview", handler.BodyHandler(controller.OptionsPreview, handler.WithUnmarshalMessage("請求無法解析")))
	app.Post("/api/todo-connectors/suggest", handler.BodyHandler(controller.Suggest, handler.WithUnmarshalMessage("請求無法解析")))
	app.Patch("/api/todo-connectors/:id", handler.BodyHandler(controller.Update, handler.WithUnmarshalMessage("請求無法解析")))
	app.Delete("/api/todo-connectors/:id", handler.EmptyHandler(controller.Delete))
	app.Post("/api/todo-connectors/:id/tools", handler.EmptyHandler(controller.Tools))
	app.Post("/api/todo-connectors/:id/preview", handler.EmptyHandler(controller.Preview))
	app.Post("/api/todo-connectors/:id/test-push", handler.EmptyHandler(controller.TestPush))
	app.Post("/api/todo-connectors/:id/params/:name/refresh-options", handler.EmptyHandler(controller.RefreshOptions))
	app.Get("/api/todo-param-defs", handler.EmptyHandler(controller.ParamDefs))
	app.Get("/api/todo-sync/settings", handler.EmptyHandler(controller.GetSettings))
	app.Patch("/api/todo-sync/settings", handler.BodyHandler(controller.PatchSettings, handler.WithUnmarshalMessage("請求無法解析")))
	app.Get("/api/todo-sync/status", handler.EmptyHandler(controller.Status))
	app.Post("/api/todo-sync/run", handler.EmptyHandler(controller.Run))
	return &harness{app: app, store: store, remote: remote, todos: todos, publisher: publisher, trigger: trigger, suggester: suggester, options: options, refresher: refresher}
}

func (h *harness) send(t *testing.T, method, path, body string) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response, err := h.app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

func decodeObject(t *testing.T, body string) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return decoded
}

const connectorBody = `{"name":"Notion 工作","enabled":true,"url":"http://a.example/mcp","token":"secret-abcd","create_tool":"create_task",
	"create_args":{"name":"{{title}}","project":"{{param.project}}","status":"{{status}}"},"id_path":"id",
	"status_map":{"open":"未開始","doing":"進行中","done":"已完成","cancelled":null},
	"params":[{"name":"project","label":"專案","description":"Notion 專案","required":true,"default":"MIR"}]}`

func (h *harness) create(t *testing.T) {
	t.Helper()
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", connectorBody); status != http.StatusCreated || body != `{"id":1,"ok":true}` && body != `{"ok":true,"id":1}` {
		t.Fatalf("create: %d %s", status, body)
	}
}

// Feature: 連接器 API
//
//	Scenario: 建立回 201，列表只露出 token_set 與最後四碼、不含 token，參數定義與範本原樣（go-todo-sync: Connector and parameter parity）
//	  Given 帶 token secret-abcd 與一個參數的連接器
//	  When 建立後列出
//	  Then 建立回 201 與 id；列表有 token_set=true、token_hint=abcd，整個回應不含 secret-abcd；params、create_args、status_map（含 null）原樣
func Test_Controller_CreateAndList_NeverReturnsTheToken(t *testing.T) {
	h := newHarness(t)
	h.create(t)

	status, body := h.send(t, http.MethodGet, "/api/todo-connectors", "")

	listed := decodeObject(t, body)["connectors"].([]any)[0].(map[string]any)
	params := listed["params"].([]any)
	statuses := listed["status_map"].(map[string]any)
	if status != http.StatusOK || strings.Contains(body, "secret-abcd") || listed["token_set"] != true || listed["token_hint"] != "abcd" || listed["name"] != "Notion 工作" ||
		len(params) != 1 || params[0].(map[string]any)["default"] != "MIR" || statuses["cancelled"] != nil || listed["update_tool"] != nil || listed["update_args"] != nil ||
		listed["create_args"].(map[string]any)["project"] != "{{param.project}}" {
		t.Fatalf("list: %d %s", status, body)
	}
}

// Feature: 連接器 API
//
//	Scenario: 不合格的輸入回 400 與 error，缺欄位或型別錯回「請求無法解析」（go-todo-sync: Connector and parameter parity）
//	  Given 壞參數名稱、未定義的 param 佔位符、create 用 external_id、未知佔位符、同名、缺 url、enabled 型別錯、不是物件的 body
//	  When 建立
//	  Then 全部 400 且 error 有內容，沒有寫入；同名的訊息是「已有同名的連接器」
func Test_Controller_Create_Rejections_Table(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(string) string
		wantErr string
	}{
		{name: "bad param name", mutate: func(body string) string { return strings.Replace(body, `"name":"project"`, `"name":"Project-ID"`, 1) }, wantErr: "參數名稱格式不正確"},
		{name: "undefined param", mutate: func(body string) string { return strings.Replace(body, `"params":[`, `"params":[],"x":[`, 1) }, wantErr: "param.project"},
		{name: "external id in create", mutate: func(body string) string { return strings.Replace(body, `"{{status}}"`, `"{{external_id}}"`, 1) }, wantErr: "external_id"},
		{name: "unknown placeholder", mutate: func(body string) string { return strings.Replace(body, `{{title}}`, `{{titel}}`, 1) }, wantErr: "titel"},
		{name: "missing url", mutate: func(body string) string { return strings.Replace(body, `"url":"http://a.example/mcp",`, ``, 1) }, wantErr: "請求無法解析"},
		{name: "enabled type", mutate: func(body string) string { return strings.Replace(body, `"enabled":true`, `"enabled":"yes"`, 1) }, wantErr: "請求無法解析"},
		{name: "ftp url", mutate: func(body string) string {
			return strings.Replace(body, `http://a.example/mcp`, `ftp://a.example/mcp`, 1)
		}, wantErr: "MCP 網址必須是 http 或 https"},
		{name: "not an object", mutate: func(string) string { return `[1]` }, wantErr: "請求無法解析"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			h := newHarness(t)

			status, body := h.send(t, http.MethodPost, "/api/todo-connectors", testCase.mutate(connectorBody))

			decoded := decodeObject(t, body)
			listed, _ := h.store.List(t.Context())
			if status != http.StatusBadRequest || decoded["ok"] != false || !strings.Contains(decoded["error"].(string), testCase.wantErr) || len(listed) != 0 {
				t.Fatalf("%d %s, stored %d", status, body, len(listed))
			}
		})
	}
	h := newHarness(t)
	h.create(t)
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", connectorBody); status != http.StatusBadRequest || !strings.Contains(body, "已有同名的連接器") {
		t.Fatalf("duplicate: %d %s", status, body)
	}
}

// Feature: 連接器 API
//
//	Scenario: PATCH 沒帶 token 保留原值；改網址沒帶 token 就清掉；帶 token 存新的；不存在回 404（go-todo-sync: Connector and parameter parity）
//	  Given token secret-abcd 的連接器
//	  When 只改名稱、改網址、改網址並帶 token、改不存在的 id、帶壞的範本、刪除、再刪
//	  Then token_set 依序是 true、false、true；404 文字是「找不到該連接器」；壞範本 400；刪除後列表為空且再刪 404
func Test_Controller_Update_TokenFollowsTheURL(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	tokenSet := func() bool {
		connector, _ := h.store.Get(t.Context(), 1)
		return connector.Token != ""
	}

	renameStatus, renameBody := h.send(t, http.MethodPatch, "/api/todo-connectors/1", `{"name":"改名"}`)
	afterRename := tokenSet()
	moveStatus, _ := h.send(t, http.MethodPatch, "/api/todo-connectors/1", `{"url":"http://b.example/mcp"}`)
	afterMove := tokenSet()
	replaceStatus, _ := h.send(t, http.MethodPatch, "/api/todo-connectors/1", `{"url":"http://c.example/mcp","token":"fresh-token"}`)
	afterReplace := tokenSet()
	missingStatus, missingBody := h.send(t, http.MethodPatch, "/api/todo-connectors/99", `{"name":"x"}`)
	badStatus, badBody := h.send(t, http.MethodPatch, "/api/todo-connectors/1", `{"create_args":{"a":"{{nope}}"}}`)
	deleteStatus, deleteBody := h.send(t, http.MethodDelete, "/api/todo-connectors/1", "")
	_, emptied := h.send(t, http.MethodGet, "/api/todo-connectors", "")
	againStatus, _ := h.send(t, http.MethodDelete, "/api/todo-connectors/1", "")

	if renameStatus != http.StatusOK || renameBody != `{"ok":true}` || !afterRename || moveStatus != http.StatusOK || afterMove || replaceStatus != http.StatusOK || !afterReplace {
		t.Fatalf("rename %d %s (%v), move %d (%v), replace %d (%v)", renameStatus, renameBody, afterRename, moveStatus, afterMove, replaceStatus, afterReplace)
	}
	if missingStatus != http.StatusNotFound || missingBody != `{"ok":false,"error":"找不到該連接器"}` || badStatus != http.StatusBadRequest || !strings.Contains(badBody, "nope") ||
		deleteStatus != http.StatusOK || deleteBody != `{"ok":true}` || !strings.Contains(emptied, `"connectors":[]`) || againStatus != http.StatusNotFound {
		t.Fatalf("missing %d %s, bad %d %s, delete %d %s, list %s, again %d", missingStatus, missingBody, badStatus, badBody, deleteStatus, deleteBody, emptied, againStatus)
	}
}

// Feature: 連接器 API
//
//	Scenario: 工具清單：已存的連接器、儲存前探測（帶 token／沿用已存 token／網址不合格／id 不存在）、伺服器失敗回 502 且不含 token（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器與會列出 create_task 的伺服器
//	  When 以 id 讀工具、探測帶 token、探測帶 id 與同網址、探測 ftp 網址、探測不存在的 id、伺服器失敗
//	  Then 200 與工具（name、description、input_schema）；探測送出的 token 依序是 typed、secret-abcd；ftp 400；不存在 404；失敗 502 且錯誤不含 secret-abcd
func Test_Controller_Tools(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	description := "make a task"
	h.remote.Tools = []todosync.RemoteTool{{Name: "create_task", Description: &description, InputSchema: map[string]any{"type": "object"}}}

	byID, byIDBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/tools", "")
	typed, _ := h.send(t, http.MethodPost, "/api/todo-connectors/tools", `{"url":"http://z.example/mcp","token":"typed"}`)
	reused, _ := h.send(t, http.MethodPost, "/api/todo-connectors/tools", `{"url":"http://a.example/mcp","id":1}`)
	ftp, _ := h.send(t, http.MethodPost, "/api/todo-connectors/tools", `{"url":"ftp://x"}`)
	missing, _ := h.send(t, http.MethodPost, "/api/todo-connectors/tools", `{"url":"http://a.example/mcp","id":99}`)
	badBody, _ := h.send(t, http.MethodPost, "/api/todo-connectors/tools", `{"id":1}`)
	h.remote.ListError = errors.New("refused for secret-abcd")
	failed, failedBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/tools", "")

	tool := decodeObject(t, byIDBody)["tools"].([]any)[0].(map[string]any)
	var tokens []string
	for _, made := range h.remote.Calls() {
		tokens = append(tokens, made.Token)
	}
	if byID != http.StatusOK || tool["name"] != "create_task" || tool["description"] != "make a task" || tool["input_schema"].(map[string]any)["type"] != "object" ||
		typed != http.StatusOK || reused != http.StatusOK || strings.Join(tokens[:3], ",") != "secret-abcd,typed,secret-abcd" {
		t.Fatalf("by id %d %s, typed %d, reused %d, tokens %v", byID, byIDBody, typed, reused, tokens)
	}
	if ftp != http.StatusBadRequest || missing != http.StatusNotFound || badBody != http.StatusBadRequest || failed != http.StatusBadGateway || strings.Contains(failedBody, "secret-abcd") || !strings.Contains(failedBody, `"ok":false`) {
		t.Fatalf("ftp %d, missing %d, bad body %d, failed %d %s", ftp, missing, badBody, failed, failedBody)
	}
}

// Feature: 連接器 API
//
//	Scenario: 預覽不連外部伺服器，body 可省略；找不到待辦或連接器回 404（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器與一筆待辦
//	  When 預覽（無 body、空物件、帶 todo_id）、預覽不存在的待辦與連接器、todo_id 型別錯
//	  Then 200 且 create_args 帶範例或待辦的標題；update_args 為 null；404；400；沒有外部呼叫
func Test_Controller_Preview(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	id := h.todos.Seed(todoRow("報價單"))

	noBody, noBodyBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/preview", "")
	empty, _ := h.send(t, http.MethodPost, "/api/todo-connectors/1/preview", `{}`)
	real, realBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/preview", `{"todo_id":`+itoa(id)+`}`)
	missingTodo, _ := h.send(t, http.MethodPost, "/api/todo-connectors/1/preview", `{"todo_id":999}`)
	missingConnector, _ := h.send(t, http.MethodPost, "/api/todo-connectors/99/preview", `{}`)
	wrongType, _ := h.send(t, http.MethodPost, "/api/todo-connectors/1/preview", `{"todo_id":"x"}`)

	sample := decodeObject(t, noBodyBody)
	if noBody != http.StatusOK || empty != http.StatusOK || sample["ok"] != true || sample["create_args"].(map[string]any)["name"] != "範例待辦" || sample["update_args"] != nil ||
		real != http.StatusOK || decodeObject(t, realBody)["create_args"].(map[string]any)["name"] != "報價單" {
		t.Fatalf("no body %d %s, real %d %s", noBody, noBodyBody, real, realBody)
	}
	if missingTodo != http.StatusNotFound || missingConnector != http.StatusNotFound || wrongType != http.StatusBadRequest || len(h.remote.Calls()) != 0 {
		t.Fatalf("missing todo %d, missing connector %d, wrong type %d, calls %v", missingTodo, missingConnector, wrongType, h.remote.Calls())
	}
}

// Feature: 連接器 API
//
//	Scenario: 試推送的狀態碼與內容：成功 200、讀不到編號 200 且 ok=false、工具回報錯誤與連不上 502（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器與四種伺服器回應
//	  When 各試推送一次
//	  Then 200 帶 external_id；200 帶 ok=false 與原文；502 帶 result；502 帶 arguments 且錯誤不含 token
func Test_Controller_TestPush(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	h.remote.Result = todosync.ToolResult{Text: `{"id":"EXT-9"}`}
	readStatus, readBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", "")
	h.remote.Result = todosync.ToolResult{Text: "已建立任務"}
	unreadableStatus, unreadableBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", "")
	h.remote.Result = todosync.ToolResult{Text: "權限不足", IsError: true}
	toolStatus, toolBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", "")
	h.remote.CallError = errors.New("refused for secret-abcd")
	callStatus, callBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", "")
	missingStatus, _ := h.send(t, http.MethodPost, "/api/todo-connectors/99/test-push", "")

	read, unreadable, tool, call := decodeObject(t, readBody), decodeObject(t, unreadableBody), decodeObject(t, toolBody), decodeObject(t, callBody)
	if readStatus != http.StatusOK || read["ok"] != true || read["external_id"] != "EXT-9" || read["arguments"].(map[string]any)["name"] != "telebrain 連線測試" {
		t.Fatalf("read %d %s", readStatus, readBody)
	}
	if unreadableStatus != http.StatusOK || unreadable["ok"] != false || unreadable["result"] != "已建立任務" || !strings.Contains(unreadable["error"].(string), "無法讀取外部編號") {
		t.Fatalf("unreadable %d %s", unreadableStatus, unreadableBody)
	}
	if toolStatus != http.StatusBadGateway || tool["result"] != "權限不足" || callStatus != http.StatusBadGateway || strings.Contains(callBody, "secret-abcd") || call["arguments"] == nil || missingStatus != http.StatusNotFound {
		t.Fatalf("tool %d %s, call %d %s, missing %d", toolStatus, toolBody, callStatus, callBody, missingStatus)
	}
}

// Feature: 連線測試推送的參數
//
//	Scenario: 試推送的 body 帶 params：沒帶或空物件用預設值、帶值就用該值、必填空白回 400 列出顯示名稱且不呼叫外部、型別不對回 400（todo-connector-params: Test push uses the default / Value chosen in the confirmation / Missing required parameter）
//	  Given 專案參數預設 MIR 的連接器；另一個必填專案參數沒有預設的連接器
//	  When 試推送帶空 body、{}、{"params":{"project":"TOP"}}、{"params":{"project":1}}、不是物件的 body；必填的連接器帶 {}
//	  Then 呼叫的 project 依序是 MIR、MIR、TOP；型別不對與不是物件回 400 且沒有呼叫；必填的回 400，error 含「專案」，沒有呼叫外部
func Test_Controller_TestPush_Params(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	h.remote.Result = todosync.ToolResult{Text: `{"id":"EXT-9"}`}
	projects := []string{}
	for _, body := range []string{"", `{}`, `{"params":{"project":"TOP"}}`} {
		status, response := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", body)
		if status != http.StatusOK {
			t.Fatalf("body %q: %d %s", body, status, response)
		}
		projects = append(projects, decodeObject(t, response)["arguments"].(map[string]any)["project"].(string))
	}
	wrongType, _ := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", `{"params":{"project":1}}`)
	notObject, _ := h.send(t, http.MethodPost, "/api/todo-connectors/1/test-push", `[1]`)
	if strings.Join(projects, ",") != "MIR,MIR,TOP" || wrongType != http.StatusBadRequest || notObject != http.StatusBadRequest || len(h.remote.Calls()) != 3 {
		t.Fatalf("projects %v, wrong type %d, not an object %d, calls %d", projects, wrongType, notObject, len(h.remote.Calls()))
	}

	required := strings.Replace(strings.Replace(connectorBody, `,"default":"MIR"`, ``, 1), `Notion 工作`, `Notion 必填`, 1)
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", required); status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	status, body := h.send(t, http.MethodPost, "/api/todo-connectors/2/test-push", `{}`)
	if status != http.StatusBadRequest || !strings.Contains(decodeObject(t, body)["error"].(string), "專案") || len(h.remote.Calls()) != 3 {
		t.Fatalf("required: %d %s, calls %d", status, body, len(h.remote.Calls()))
	}
}

const previewSource = `{"tool":"list_projects","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}`

// Feature: 存檔前抓選項
//
//	Scenario: 用網址與選項來源抓選項；失敗是 200 加 options_error 且不含 token；不合法回 400、不存在的 id 回 404；不建立連接器（todo-connector-params: Parameter options can be fetched before saving / Failed preview fetch）
//	  Given 沒有已存連接器與回兩個專案的伺服器
//	  When 預覽成功、伺服器失敗（錯誤帶 token）、ftp 網址、缺選項來源、缺網址、不存在的 id
//	  Then 200 帶兩個 value／label 選項與 options_error null；200 帶空選項與不含 token 的 options_error；其餘 400 或 404 的 error；連接器列表仍是空的
func Test_Controller_OptionsPreview(t *testing.T) {
	h := newHarness(t)
	h.remote.Result = todosync.ToolResult{Structured: map[string]any{"projects": []any{map[string]any{"id": "p-1", "name": "Alpha"}, map[string]any{"id": "p-2", "name": "Beta"}}}}
	preview := func(body string) (int, map[string]any) {
		status, response := h.send(t, http.MethodPost, "/api/todo-connectors/options-preview", body)
		return status, decodeObject(t, response)
	}
	request := func(rest string) string {
		return `{"url":"http://a.example/mcp","token":"typed-secret","options_source":` + previewSource + rest + `}`
	}

	okStatus, ok := preview(request(""))
	options := ok["options"].([]any)
	if okStatus != http.StatusOK || ok["ok"] != true || len(options) != 2 || options[0].(map[string]any)["value"] != "p-1" || options[1].(map[string]any)["label"] != "Beta" || ok["options_error"] != nil {
		t.Fatalf("ok %d %+v", okStatus, ok)
	}
	h.remote.CallError = errors.New("refused typed-secret")
	failedStatus, failed := preview(request(""))
	failedText, _ := json.Marshal(failed)
	if failedStatus != http.StatusOK || len(failed["options"].([]any)) != 0 || failed["options_error"] == nil || strings.Contains(string(failedText), "typed-secret") {
		t.Fatalf("failed %d %s", failedStatus, failedText)
	}
	h.remote.CallError = nil
	calls := len(h.remote.Calls())
	ftp, _ := preview(`{"url":"ftp://x","options_source":` + previewSource + `}`)
	noSource, _ := preview(`{"url":"http://a.example/mcp"}`)
	noURL, _ := preview(`{"options_source":` + previewSource + `}`)
	noConnector, _ := preview(request(`,"id":99`))
	listed, listBody := h.send(t, http.MethodGet, "/api/todo-connectors", "")
	if ftp != http.StatusBadRequest || noSource != http.StatusBadRequest || noURL != http.StatusBadRequest || noConnector != http.StatusNotFound || len(h.remote.Calls()) != calls {
		t.Fatalf("ftp %d, no source %d, no url %d, no connector %d, calls %d→%d", ftp, noSource, noURL, noConnector, calls, len(h.remote.Calls()))
	}
	if listed != http.StatusOK || len(decodeObject(t, listBody)["connectors"].([]any)) != 0 {
		t.Fatalf("connectors %d %s", listed, listBody)
	}
}

// Feature: 同步設定 API
//
//	Scenario: 讀取預設值、PATCH 只改帶的欄位，間隔超出 1–24 或預設連接器不存在回 400 且不變，型別錯回 400（go-todo-sync: Connector and parameter parity）
//	  Given 一個連接器
//	  When 讀取、設間隔 0、設不存在的預設連接器、設間隔 6 與該連接器、只改間隔、設 null、間隔型別錯
//	  Then 預設是 3 小時且沒有預設連接器；前兩者 400；之後依序是 6＋連接器、12＋連接器、12＋null；型別錯 400
func Test_Controller_Settings(t *testing.T) {
	h := newHarness(t)
	h.create(t)

	_, initial := h.send(t, http.MethodGet, "/api/todo-sync/settings", "")
	zero, zeroBody := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"interval_hours":0}`)
	missing, _ := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"default_connector_id":99}`)
	_, first := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"interval_hours":6,"default_connector_id":1}`)
	_, second := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"interval_hours":12}`)
	_, third := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"default_connector_id":null}`)
	wrongType, _ := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"interval_hours":"x"}`)

	equal := func(body string, want map[string]any) bool {
		got := decodeObject(t, body)
		return got["ok"] == true && got["interval_hours"] == want["interval_hours"] && got["default_connector_id"] == want["default_connector_id"]
	}
	if !equal(initial, map[string]any{"interval_hours": float64(3), "default_connector_id": nil}) || zero != http.StatusBadRequest || !strings.Contains(zeroBody, "間隔必須是 1 到 24 小時") || missing != http.StatusBadRequest {
		t.Fatalf("initial %s, zero %d %s, missing %d", initial, zero, zeroBody, missing)
	}
	if !equal(first, map[string]any{"interval_hours": float64(6), "default_connector_id": float64(1)}) || !equal(second, map[string]any{"interval_hours": float64(12), "default_connector_id": float64(1)}) ||
		!equal(third, map[string]any{"interval_hours": float64(12), "default_connector_id": nil}) || wrongType != http.StatusBadRequest {
		t.Fatalf("first %s, second %s, third %s, wrong type %d", first, second, third, wrongType)
	}
}

// Feature: 同步 API
//
//	Scenario: 狀態回報 running 與每個連接器；手動執行 202、進行中 409、服務未啟動 503（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 一個連接器；觸發器依序回成功、忙碌、未就緒
//	  When 取狀態、連續觸發三次
//	  Then 狀態有 running 與該連接器（沒跑過時間為 null）；202 {"ok":true}；409 {"ok":false,"error":"正在同步"}；503
func Test_Controller_StatusAndRun(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	h.trigger.running = true

	statusCode, statusBody := h.send(t, http.MethodGet, "/api/todo-sync/status", "")
	accepted, acceptedBody := h.send(t, http.MethodPost, "/api/todo-sync/run", "")
	h.trigger.err = todosync.ErrBusy
	busy, busyBody := h.send(t, http.MethodPost, "/api/todo-sync/run", "")
	h.trigger.err = todosync.ErrNotReady
	notReady, _ := h.send(t, http.MethodPost, "/api/todo-sync/run", "")

	status := decodeObject(t, statusBody)
	connector := status["connectors"].([]any)[0].(map[string]any)
	if statusCode != http.StatusOK || status["running"] != true || connector["name"] != "Notion 工作" || connector["started_at"] != nil || connector["pending"] != float64(0) ||
		connector["missing_todos"] != float64(0) || len(connector["missing_params"].([]any)) != 0 {
		t.Fatalf("status %d %s", statusCode, statusBody)
	}
	if accepted != http.StatusAccepted || acceptedBody != `{"ok":true}` || busy != http.StatusConflict || busyBody != `{"error":"正在同步","ok":false}` && busyBody != `{"ok":false,"error":"正在同步"}` || notReady != http.StatusServiceUnavailable {
		t.Fatalf("run: %d %s, busy %d %s, not ready %d", accepted, acceptedBody, busy, busyBody, notReady)
	}
}

const suggestionAnswer = `{"create_tool":"create_task","create_args":{"name":"{{title}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[],"notes":"確認專案"}`

// Feature: 連接器 API
//
//	Scenario: POST /api/todo-connectors/suggest 讀外部伺服器的工具清單、回 agent 的建議，不存任何連接器；工具名稱不在清單內、agent 失敗回 502，分析逾時回 504，網址或本文不合法回 400，伺服器讀不到回 502（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 伺服器列出 create_task 與 update_task；agent 回答合法建議
//	  When 建議；agent 改回清單外的工具；agent 失敗；agent 逾時；網址不是 http；缺網址；伺服器讀不到
//	  Then 200 帶 ok、create_tool、update_tool 為 null、status_map 四個鍵、params 為空陣列、notes；連接器列表仍是空的；其餘依序 502、502、504、400、400、502
func Test_Controller_Suggest(t *testing.T) {
	h := newHarness(t)
	h.remote.Tools = []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{}}, {Name: "update_task", InputSchema: map[string]any{}}}
	body := `{"url":"http://z.example/mcp","token":"typed"}`
	h.suggester.answer = suggestionAnswer

	status, ok := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	_, listed := h.send(t, http.MethodGet, "/api/todo-connectors", "")
	h.suggester.answer = strings.Replace(suggestionAnswer, "create_task", "delete_everything", 1)
	unknown, _ := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	h.suggester.failure = errors.New("agent exploded")
	failed, _ := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	h.suggester.failure = context.DeadlineExceeded
	h.suggester.answer = suggestionAnswer
	ftp, _ := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", `{"url":"ftp://x"}`)
	noURL, _ := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", `{"token":"x"}`)
	h.remote.ListError = errors.New("refused for typed")
	h.suggester.failure = nil
	unreachable, unreachableBody := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)

	suggestion := decodeObject(t, ok)
	statuses, _ := suggestion["status_map"].(map[string]any)
	params, isList := suggestion["params"].([]any)
	if status != http.StatusOK || suggestion["ok"] != true || suggestion["create_tool"] != "create_task" || suggestion["update_tool"] != nil || len(statuses) != 4 || !isList || len(params) != 0 || suggestion["notes"] != "確認專案" {
		t.Fatalf("suggest: %d %s", status, ok)
	}
	if strings.TrimSpace(listed) != `{"connectors":[],"ok":true}` && strings.TrimSpace(listed) != `{"ok":true,"connectors":[]}` {
		t.Fatalf("listed = %s", listed)
	}
	if unknown != http.StatusBadGateway || failed != http.StatusBadGateway || ftp != http.StatusBadRequest || noURL != http.StatusBadRequest || unreachable != http.StatusBadGateway || strings.Contains(unreachableBody, "typed") {
		t.Fatalf("unknown %d, failed %d, ftp %d, no url %d, unreachable %d %s", unknown, failed, ftp, noURL, unreachable, unreachableBody)
	}
}

// Feature: 連接器 API
//
//	Scenario: POST /api/todo-connectors/suggest 回應帶建議參數的 options_source 與 instruction；沒有參數時 instruction 為空字串
//	  Given 伺服器列出 create_task 與 list_projects；agent 建議 project 參數，選項來源為 list_projects
//	  When 建議；agent 改回沒有參數的建議
//	  Then 第一次 params[0].options_source.tool 為 list_projects、instruction 提到 mytodo_type_list；第二次 instruction 為空字串
func Test_Controller_Suggest_ReturnsTheInstructionDraft(t *testing.T) {
	h := newHarness(t)
	h.remote.Tools = []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{}}, {Name: "list_projects", InputSchema: map[string]any{}}}
	body := `{"url":"http://z.example/mcp"}`
	h.suggester.answer = `{"create_tool":"create_task","create_args":{"name":"{{title}}","project":"{{param.project}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[{"name":"project","label":"專案","description":"","required":true,"default":null,"options_source":{"tool":"list_projects","args":{},"list_path":"projects","value_path":"id","label_path":"name"}}],"notes":""}`

	status, withSource := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	h.suggester.answer = suggestionAnswer
	_, withoutParams := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)

	suggestion := decodeObject(t, withSource)
	params, _ := suggestion["params"].([]any)
	first, _ := params[0].(map[string]any)
	source, _ := first["options_source"].(map[string]any)
	instruction, _ := suggestion["instruction"].(string)
	if status != http.StatusOK || source["tool"] != "list_projects" || !strings.Contains(instruction, "mytodo_type_list") {
		t.Fatalf("suggest with a source: %d %s", status, withSource)
	}
	empty, present := decodeObject(t, withoutParams)["instruction"]
	if !present || empty != "" {
		t.Fatalf("suggest without params = %s", withoutParams)
	}
}

// Feature: 連接器 API
//
//	Scenario: POST /api/todo-connectors/suggest 對唯讀選項來源實際試抓，回應的參數帶 options，或帶 options_note
//	  Given 伺服器的 list_projects 回傳 result.items；agent 先猜 projects，再挑 result.items、key、title
//	  When 建議；再讓 agent 挑出不存在的路徑；再把選項來源工具改名 sync_projects（沒有標註）
//	  Then 第一次 params[0] 的 list_path 為 result.items 且 options 為 MIR／MIR 專案、沒有 options_note；第二次沒有 options、有 options_note；第三次 options_note 為「工具未標示唯讀，未試抓」
func Test_Controller_Suggest_SamplesTheOptionsSource(t *testing.T) {
	h := newHarness(t)
	h.remote.Tools = []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{}}, {Name: "list_projects", InputSchema: map[string]any{}}}
	h.remote.Result = todosync.ToolResult{Structured: map[string]any{"result": map[string]any{"items": []any{map[string]any{"key": "MIR", "title": "MIR 專案"}}}}}
	body := `{"url":"http://z.example/mcp"}`
	h.suggester.answer = `{"create_tool":"create_task","create_args":{"name":"{{title}}","project":"{{param.project}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[{"name":"project","label":"專案","description":"","required":true,"default":null,"options_source":{"tool":"list_projects","args":{},"list_path":"projects","value_path":"id","label_path":"name"}}],"notes":""}`
	h.suggester.later = `{"list_path":"result.items","value_path":"key","label_path":"title"}`

	_, adopted := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	h.suggester.asked = 0
	h.suggester.later = `{"list_path":"result.items","value_path":"nope","label_path":"title"}`
	_, rejected := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)
	h.suggester.asked = 0
	h.remote.Tools[1].Name = "sync_projects"
	h.suggester.answer = strings.Replace(h.suggester.answer, "list_projects", "sync_projects", 1)
	_, unmarked := h.send(t, http.MethodPost, "/api/todo-connectors/suggest", body)

	first := func(raw string) map[string]any {
		params, _ := decodeObject(t, raw)["params"].([]any)
		param, _ := params[0].(map[string]any)
		return param
	}
	source, _ := first(adopted)["options_source"].(map[string]any)
	options, _ := first(adopted)["options"].([]any)
	if source["list_path"] != "result.items" || len(options) != 1 || first(adopted)["options_note"] != nil {
		t.Fatalf("adopted: %s", adopted)
	}
	if option, _ := options[0].(map[string]any); option["value"] != "MIR" || option["label"] != "MIR 專案" {
		t.Fatalf("option: %s", adopted)
	}
	rejectedSource, _ := first(rejected)["options_source"].(map[string]any)
	if note, _ := first(rejected)["options_note"].(string); first(rejected)["options"] != nil || note == "" || rejectedSource["list_path"] != "projects" {
		t.Fatalf("rejected: %s", rejected)
	}
	if first(unmarked)["options"] != nil || first(unmarked)["options_note"] != "工具未標示唯讀，未試抓" {
		t.Fatalf("unmarked: %s", unmarked)
	}
}

// Feature: 連接器 API
//
//	Scenario: 分析逾時回 504 與「分析逾時」（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 伺服器讀得到；agent 在逾時前沒回答
//	  When 建議
//	  Then 504，error 為「分析逾時」
func Test_Controller_Suggest_TimesOut(t *testing.T) {
	h := newHarness(t)
	h.remote.Tools = []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{}}}
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	slow := &slowSuggester{}
	controller := todosyncctrl.NewController(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
		query.NewSuggestConnector(query.NewProbeTools(h.store, h.remote), slow).WithTimeout(20*time.Millisecond), nil, nil)
	app.Post("/api/todo-connectors/options-preview", handler.BodyHandler(controller.OptionsPreview, handler.WithUnmarshalMessage("請求無法解析")))
	app.Post("/api/todo-connectors/suggest", handler.BodyHandler(controller.Suggest, handler.WithUnmarshalMessage("請求無法解析")))
	request := httptest.NewRequest(http.MethodPost, "/api/todo-connectors/suggest", strings.NewReader(`{"url":"http://z.example/mcp"}`))
	request.Header.Set("Content-Type", "application/json")

	response, err := app.Test(request, fiber.TestConfig{Timeout: 5 * time.Second, FailOnTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)

	if response.StatusCode != http.StatusGatewayTimeout || decodeObject(t, string(content))["error"] != "分析逾時" {
		t.Fatalf("status %d %s", response.StatusCode, content)
	}
}

// slowSuggester never answers before its context ends.
type slowSuggester struct{}

func (slowSuggester) Suggest(ctx context.Context, _ string) (string, error) {
	<-ctx.Done()
	return "", ctx.Err()
}

const sourcedBody = `{"name":"Notion 工作","enabled":true,"url":"http://a.example/mcp","token":"secret-abcd","create_tool":"create_task",
	"create_args":{"name":"{{title}}","project":"{{param.project}}"},"id_path":"id",
	"status_map":{"open":"未開始","doing":"進行中","done":"已完成","cancelled":null},
	"params":[{"name":"project","label":"專案","description":"","required":false,"default":null,
		"options_source":{"tool":"list_projects","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}},
		{"name":"note","label":"備註","description":"","required":false,"default":null}]}`

func (h *harness) createSourced(t *testing.T) {
	t.Helper()
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", sourcedBody); status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
}

func listedParams(t *testing.T, h *harness) []any {
	t.Helper()
	status, body := h.send(t, http.MethodGet, "/api/todo-connectors", "")
	if status != http.StatusOK {
		t.Fatalf("list: %d %s", status, body)
	}
	return decodeObject(t, body)["connectors"].([]any)[0].(map[string]any)["params"].([]any)
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 列表帶每個參數的 options、options_fetched_at、options_error 與 options_source；沒有來源的參數是空選項與 null；存檔後排了背景抓取
func Test_Controller_List_ShowsTheCachedOptionsOfEachParameter(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)
	fetchedAt := time.Date(2026, 12, 2, 2, 30, 0, 0, time.UTC)
	failure := "外部 MCP 逾時"
	h.options.Set(1, "project", todosync.ParamOptions{Options: []todosync.Option{{Value: "p-1", Label: "Alpha"}, {Value: "p-2", Label: "Beta"}}, FetchedAt: &fetchedAt, Error: &failure})

	params := listedParams(t, h)

	project, note := params[0].(map[string]any), params[1].(map[string]any)
	options := project["options"].([]any)
	source := project["options_source"].(map[string]any)
	if len(options) != 2 || options[0].(map[string]any)["value"] != "p-1" || options[0].(map[string]any)["label"] != "Alpha" || project["options_fetched_at"] != "2026-12-02 10:30" ||
		project["options_error"] != failure || source["tool"] != "list_projects" || source["list_path"] != "projects" || source["args"].(map[string]any)["archived"] != false {
		t.Fatalf("project %+v", project)
	}
	if opts, isList := note["options"].([]any); !isList || len(opts) != 0 || note["options_fetched_at"] != nil || note["options_error"] != nil || note["options_source"] != nil {
		t.Fatalf("note %+v", note)
	}
	if len(h.refresher.Async) != 1 || h.refresher.Async[0] != 1 {
		t.Fatalf("background fetches %v", h.refresher.Async)
	}
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 列表只用一個查詢取回所有連接器的選項，沒有選項來源的連接器不在查詢裡
func Test_Controller_List_ReadsTheOptionsOfAllConnectorsInOneQuery(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)
	plain := strings.Replace(connectorBody, `"name":"Notion 工作"`, `"name":"第二個"`, 1)
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", plain); status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}
	third := strings.Replace(sourcedBody, `"name":"Notion 工作"`, `"name":"第三個"`, 1)
	if status, body := h.send(t, http.MethodPost, "/api/todo-connectors", third); status != http.StatusCreated {
		t.Fatalf("create: %d %s", status, body)
	}

	if status, body := h.send(t, http.MethodGet, "/api/todo-connectors", ""); status != http.StatusOK {
		t.Fatalf("list: %d %s", status, body)
	}

	if len(h.options.Queries) != 1 || len(h.options.Queries[0]) != 2 || h.options.Queries[0][0] != 1 || h.options.Queries[0][1] != 3 {
		t.Fatalf("queries %v", h.options.Queries)
	}
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 建立與更新時不合格的 options_source 回 400，已存的連接器不變
func Test_Controller_OptionsSource_Rejections(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)
	broken := strings.Replace(sourcedBody, `"args":{"archived":false}`, `"args":{"q":"{{title}}"}`, 1)

	createStatus, createBody := h.send(t, http.MethodPost, "/api/todo-connectors", strings.Replace(broken, `"name":"Notion 工作"`, `"name":"另一個"`, 1))
	patch := `{"params":` + broken[strings.Index(broken, `"params":`)+len(`"params":`):len(broken)-1] + `}`
	updateStatus, updateBody := h.send(t, http.MethodPatch, "/api/todo-connectors/1", patch)

	params := listedParams(t, h)
	if createStatus != http.StatusBadRequest || !strings.Contains(createBody, "選項來源") || updateStatus != http.StatusBadRequest || !strings.Contains(updateBody, "選項來源") ||
		params[0].(map[string]any)["options_source"].(map[string]any)["args"].(map[string]any)["archived"] != false {
		t.Fatalf("create %d %s, update %d %s", createStatus, createBody, updateStatus, updateBody)
	}
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 只改名稱的 PATCH 不會丟掉參數的 options_source，並排一次背景抓取
func Test_Controller_Patch_KeepsTheOptionsSource(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)

	status, body := h.send(t, http.MethodPatch, "/api/todo-connectors/1", `{"name":"改名"}`)

	source := listedParams(t, h)[0].(map[string]any)["options_source"]
	if status != http.StatusOK || source == nil || len(h.refresher.Async) != 2 {
		t.Fatalf("patch %d %s, source %v, fetches %v", status, body, source, h.refresher.Async)
	}
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 刷新端點回該參數的選項、抓取時間與錯誤；連接器或參數不存在回 404；沒有選項來源回 400
func Test_Controller_RefreshOptions(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)
	fetchedAt := time.Date(2026, 12, 2, 2, 30, 0, 0, time.UTC)
	h.options.Set(1, "project", todosync.ParamOptions{Options: []todosync.Option{{Value: "p-1", Label: "Alpha"}}, FetchedAt: &fetchedAt})

	okStatus, okBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/params/project/refresh-options", "")
	noConnector, _ := h.send(t, http.MethodPost, "/api/todo-connectors/9/params/project/refresh-options", "")
	noParam, noParamBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/params/owner/refresh-options", "")
	noSource, noSourceBody := h.send(t, http.MethodPost, "/api/todo-connectors/1/params/note/refresh-options", "")
	badID, _ := h.send(t, http.MethodPost, "/api/todo-connectors/x/params/project/refresh-options", "")

	decoded := decodeObject(t, okBody)
	options := decoded["options"].([]any)
	if okStatus != http.StatusOK || decoded["ok"] != true || len(options) != 1 || decoded["options_fetched_at"] != "2026-12-02 10:30" || decoded["options_error"] != nil ||
		len(h.refresher.Sync) != 1 || h.refresher.Sync[0] != 1 {
		t.Fatalf("refresh %d %s, refreshes %v", okStatus, okBody, h.refresher.Sync)
	}
	if noConnector != http.StatusNotFound || noParam != http.StatusNotFound || !strings.Contains(noParamBody, "找不到該參數") || noSource != http.StatusBadRequest || !strings.Contains(noSourceBody, "沒有選項來源") || badID != http.StatusBadRequest {
		t.Fatalf("refusals: %d %d %s %d %s %d", noConnector, noParam, noParamBody, noSource, noSourceBody, badID)
	}
}

// Feature: 連接器 API 的參數選項
//
//	Scenario: 刷新時抓取失敗不是錯誤回應：200 帶舊選項與 options_error
func Test_Controller_RefreshOptions_AFailedFetchIsShownAsTheStateNotAsAnError(t *testing.T) {
	h := newHarness(t)
	h.createSourced(t)
	fetchedAt := time.Date(2026, 12, 2, 2, 30, 0, 0, time.UTC)
	failure := "外部工具回傳錯誤：down"
	h.options.Set(1, "project", todosync.ParamOptions{Options: []todosync.Option{{Value: "p-1", Label: "Alpha"}}, FetchedAt: &fetchedAt, Error: &failure})

	status, body := h.send(t, http.MethodPost, "/api/todo-connectors/1/params/project/refresh-options", "")

	decoded := decodeObject(t, body)
	if status != http.StatusOK || decoded["options_error"] != failure || len(decoded["options"].([]any)) != 1 {
		t.Fatalf("%d %s", status, body)
	}
}

// Feature: 手機版的參數定義
//
//	Scenario: 只回連接器的參數定義與預設連接器；連接器的網址、token、工具、範本、選項來源與選項抓取的錯誤都不在回應裡
//	  Given 帶 token secret-abcd 與一個參數的連接器，設為預設
//	  When GET 參數定義
//	  Then 只有 id 與 params（name、label、description、required、default、options），含預設連接器編號；回應不含 secret-abcd 與網址
//
// spectra-scenario: mini-app-ui / Mini App todo sheet shows a parameter table
func Test_Controller_ParamDefs_LeaveOutTheSecrets(t *testing.T) {
	h := newHarness(t)
	h.create(t)
	if status, body := h.send(t, http.MethodPatch, "/api/todo-sync/settings", `{"default_connector_id":1}`); status != http.StatusOK {
		t.Fatalf("default: %d %s", status, body)
	}

	status, body := h.send(t, http.MethodGet, "/api/todo-param-defs", "")

	decoded := decodeObject(t, body)
	connector := decoded["connectors"].([]any)[0].(map[string]any)
	param := connector["params"].([]any)[0].(map[string]any)
	if status != http.StatusOK || decoded["default_connector_id"] != float64(1) || len(connector) != 2 || connector["id"] != float64(1) {
		t.Fatalf("defs: %d %s", status, body)
	}
	if strings.Contains(body, "secret-abcd") || strings.Contains(body, "a.example") || strings.Contains(body, "create_tool") || strings.Contains(body, "options_source") || strings.Contains(body, "options_error") {
		t.Fatalf("the response leaks: %s", body)
	}
	if param["name"] != "project" || param["label"] != "專案" || param["description"] != "Notion 專案" || param["required"] != true || param["default"] != "MIR" || len(param["options"].([]any)) != 0 || len(param) != 6 {
		t.Fatalf("param %v", param)
	}
}
