package contracttests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

func projectList(count int) map[string]any {
	items := make([]any, count)
	for index := range items {
		items[index] = map[string]any{"id": fmt.Sprintf("p-%d", index+1), "name": fmt.Sprintf("專案 %d", index+1)}
	}
	return map[string]any{"projects": items}
}

func projectParam(tool string) map[string]any {
	return map[string]any{
		"name": "project", "label": "專案", "description": "", "required": false, "default": nil,
		"options_source": map[string]any{
			"tool": tool, "args": map[string]any{"archived": false},
			"list_path": "projects", "value_path": "id", "label_path": "name",
		},
	}
}

// projectState is the project parameter of the connector as GET /api/todo-connectors shows it.
func projectState(ctx context.Context, t *testing.T, inst *harness.Instance, id int64) map[string]any {
	t.Helper()
	params, _ := findConnector(ctx, t, inst, id)["params"].([]any)
	if len(params) != 1 {
		t.Fatalf("params = %v", params)
	}
	param, _ := params[0].(map[string]any)
	return param
}

func optionValues(t *testing.T, param map[string]any) []string {
	t.Helper()
	options, isList := param["options"].([]any)
	if !isList {
		t.Fatalf("options = %v", param["options"])
	}
	values := make([]string, 0, len(options))
	for _, element := range options {
		option, _ := element.(map[string]any)
		value, _ := option["value"].(string)
		values = append(values, value)
	}
	return values
}

// Feature: 連接器參數選項
//
//	Scenario: 存檔後抓到外部專案清單並快取；mytodo_type_list 帶選項；刷新失敗或超過 200 筆保留舊選項；
//	          來源改變後舊選項先消失；待辦已存的值不在選項裡時仍照原值推送
//
//	對應 todo-connector-params Parameter options are fetched from the connector and cached 五個情境
//
// spectra-scenario: todo-connector-params / Projects become choices for the brain
// spectra-scenario: todo-connector-params / Failed refresh keeps old choices
// spectra-scenario: todo-connector-params / Too many items
// spectra-scenario: todo-connector-params / Source changed
// spectra-scenario: todo-connector-params / Value no longer offered
func Test_TodoConnectorParams_OptionsAreFetchedAndCached(t *testing.T) {
	verifies(t, "todo-connector-params", "Parameter options are fetched from the connector and cached")

	mcp := harness.NewFakeMCP(t)
	create := harness.DefaultCreateScript()
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", ResultJSON: projectList(3)}, create})
	ctx, inst := startSyncInstance(t)

	body := connectorPayload("Notion", mcp.URL(), extMCPToken, "create_task")
	body["create_args"] = map[string]any{"name": "{{title}}", "project": "{{param.project}}", "status": "{{status}}"}
	body["params"] = []any{projectParam("list_projects")}
	id := createConnector(ctx, t, inst, body)
	patchSyncSettings(ctx, t, inst, http.StatusOK, map[string]any{"default_connector_id": id, "interval_hours": 3})

	// Projects become choices for the brain
	harness.Eventually(t, eventTimeout, "the options after the save", func() bool {
		return len(optionValues(t, projectState(ctx, t, inst, id))) == 3
	})
	saved := projectState(ctx, t, inst, id)
	if saved["options_fetched_at"] == nil || saved["options_error"] != nil {
		t.Fatalf("after the first fetch = %v", saved)
	}
	call := mcp.WaitCall(t, "list_projects", eventTimeout)
	if call.Arguments["archived"] != false || !strings.Contains(call.Auth, extMCPToken) {
		t.Fatalf("list_projects call = %+v", call)
	}
	client := inst.NewMCPClient(ctx, t)
	var catalog struct {
		Types []struct {
			Name   *string `json:"name"`
			Params []struct {
				Name    string `json:"name"`
				Options []struct {
					Value string `json:"value"`
					Label string `json:"label"`
				} `json:"options"`
			} `json:"params"`
		} `json:"types"`
	}
	listedTypes := inst.CallTool(ctx, t, client, "mytodo_type_list", map[string]any{})
	if err := json.Unmarshal([]byte(listedTypes), &catalog); err != nil || len(catalog.Types) == 0 {
		t.Fatalf("mytodo_type_list = %q: %v", listedTypes, err)
	}
	fallback := catalog.Types[len(catalog.Types)-1]
	if fallback.Name != nil || len(fallback.Params) != 1 || len(fallback.Params[0].Options) != 3 ||
		fallback.Params[0].Options[0].Value != "p-1" || fallback.Params[0].Options[2].Label != "專案 3" {
		t.Fatalf("mytodo_type_list = %q", listedTypes)
	}

	// Failed refresh keeps old choices
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", IsError: true, Text: "project service down"}, create})
	failed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/"+itoa(id)+"/params/project/refresh-options", nil).DecodeObject(t)
	if message, _ := failed["options_error"].(string); !strings.Contains(message, "project service down") || len(optionValues(t, failed)) != 3 {
		t.Fatalf("failed refresh = %v", failed)
	}
	if shown := projectState(ctx, t, inst, id); len(optionValues(t, shown)) != 3 || shown["options_error"] == nil || shown["options_fetched_at"] == nil {
		t.Fatalf("after the failed refresh = %v", shown)
	}

	// Too many items
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", ResultJSON: projectList(201)}, create})
	tooMany := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/"+itoa(id)+"/params/project/refresh-options", nil).DecodeObject(t)
	if message, _ := tooMany["options_error"].(string); !strings.Contains(message, "200") || len(optionValues(t, tooMany)) != 3 {
		t.Fatalf("201 items = %v", tooMany)
	}

	// Value no longer offered
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", ResultJSON: projectList(2)}, create})
	refreshed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/"+itoa(id)+"/params/project/refresh-options", nil).DecodeObject(t)
	if refreshed["options_error"] != nil || len(optionValues(t, refreshed)) != 2 {
		t.Fatalf("recovered refresh = %v", refreshed)
	}
	createTodo(ctx, t, inst, map[string]any{"title": "報價", "params": map[string]any{"project": "p-9"}})
	runTodoSync(ctx, t, inst)
	if pushed := mcp.WaitCall(t, "create_task", eventTimeout); pushed.Arguments["project"] != "p-9" {
		t.Fatalf("create args = %+v", pushed.Arguments)
	}

	// Source changed
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_workspaces", IsError: true, Text: "workspace service down"}, create})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todo-connectors/"+itoa(id), map[string]any{
		"params": []any{projectParam("list_workspaces")},
	})
	harness.Eventually(t, eventTimeout, "the new source to be tried", func() bool {
		shown := projectState(ctx, t, inst, id)
		message, _ := shown["options_error"].(string)
		return strings.Contains(message, "workspace service down")
	})
	if shown := projectState(ctx, t, inst, id); len(optionValues(t, shown)) != 0 || shown["options_fetched_at"] != nil {
		t.Fatalf("after the source changed = %v", shown)
	}

	inst.Console.Expect(ctx, t, http.StatusNotFound, http.MethodPost, "/api/todo-connectors/"+itoa(id)+"/params/owner/refresh-options", nil)
	inst.Console.Expect(ctx, t, http.StatusNotFound, http.MethodPost, "/api/todo-connectors/999/params/project/refresh-options", nil)
}

const suggestionWithOptionsSource = `{"create_tool":"create_task","create_args":{"title":"{{title}}","due":"{{due_date}}","notes":"{{content}}","project":"{{param.project}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[{"name":"project","label":"專案","description":"","required":true,"default":null,"options_source":{"tool":"list_projects","args":{},"list_path":"projects","value_path":"id","label_path":"name"}}],"notes":""}`

// Feature: 連接器 AI 建議含選項來源與給大腦的說明草稿
//
//	Scenario: 工具清單有 create_task(title, due, notes, project) 與 list_projects，建議回 project 參數與它的選項來源，
//	          並附只能從 mytodo_type_list 選項挑值的說明草稿；選項來源用建立工具、或工具不在清單內時回 502；建議不存連接器、只會呼叫唯讀的選項來源工具
//
// spectra-scenario: todo-connector-params / Listing tool becomes an options source
// spectra-scenario: todo-connector-params / Draft names the only source of choices
// spectra-scenario: todo-sync-connectors / Options source tool is not offered
// spectra-scenario: todo-sync-connectors / Options source cannot be a write tool
func Test_TodoConnectorParams_SuggestProposesOptionsSourceAndInstruction(t *testing.T) {
	verifies(t, "todo-sync-connectors", "AI-suggested connector settings")

	mcp := harness.NewFakeMCP(t)
	object := func(properties map[string]any) map[string]any {
		return map[string]any{"type": "object", "properties": properties}
	}
	mcp.SetTools([]map[string]any{
		{"name": "create_task", "description": "建立工作", "inputSchema": object(map[string]any{"title": map[string]any{"type": "string"}, "due": map[string]any{"type": "string"}, "notes": map[string]any{"type": "string"}, "project": map[string]any{"type": "string"}})},
		{"name": "list_projects", "description": "列出專案", "inputSchema": object(map[string]any{})},
	})
	ctx, inst := startSyncInstance(t)
	suggest := func(reply string, status int) map[string]any {
		t.Helper()
		inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{harness.ConnectorSuggestReplyRule(reply), pingRule()}})
		return inst.Console.Expect(ctx, t, status, http.MethodPost, "/api/todo-connectors/suggest", map[string]any{"url": mcp.URL(), "token": "secret-abcd"}).DecodeObject(t)
	}

	body := suggest(suggestionWithOptionsSource, http.StatusOK)
	params, _ := body["params"].([]any)
	if len(params) != 1 {
		t.Fatalf("params = %v", body["params"])
	}
	project, _ := params[0].(map[string]any)
	source, _ := project["options_source"].(map[string]any)
	if project["name"] != "project" || project["required"] != true || source["tool"] != "list_projects" || source["value_path"] != "id" {
		t.Fatalf("project param = %v", project)
	}
	instruction, _ := body["instruction"].(string)
	for _, want := range []string{"project", "mytodo_type_list", "value（不是 label）", "不要用其他工具", "先問使用者"} {
		if !strings.Contains(instruction, want) {
			t.Fatalf("instruction lacks %q: %s", want, instruction)
		}
	}
	if connectors := readList(t, inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-connectors", nil).DecodeObject(t), "connectors"); len(connectors) != 0 {
		t.Fatalf("suggest must not create connectors: %v", connectors)
	}
	for _, call := range mcp.ListCalls() {
		if call.Name != "list_projects" {
			t.Fatalf("suggest called a tool other than the options source: %v", mcp.ListCalls())
		}
	}

	byCreateTool := strings.Replace(suggestionWithOptionsSource, `"tool":"list_projects"`, `"tool":"create_task"`, 1)
	if refused := suggest(byCreateTool, http.StatusBadGateway); refused["error"] == nil {
		t.Fatalf("options source with the create tool = %v", refused)
	}
	unknownTool := strings.Replace(suggestionWithOptionsSource, `"tool":"list_projects"`, `"tool":"list_everything"`, 1)
	if refused := suggest(unknownTool, http.StatusBadGateway); refused["error"] == nil {
		t.Fatalf("options source with an unknown tool = %v", refused)
	}
}

const sampledSuggestion = `{"create_tool":"create_task","create_args":{"title":"{{title}}","project":"{{param.project}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[{"name":"project","label":"專案","description":"","required":true,"default":null,"options_source":{"tool":"%s","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}}],"notes":""}`

// Feature: 連接器 AI 建議試抓選項來源
//
//	Scenario: 假 MCP 的唯讀 list_projects 回傳 {"result":{"items":[{"key":"MIR","title":"MIR 專案"}]}}，agent 先猜 projects，
//	          看了結構後挑 result.items、key、title：建議的 project 參數用挑的路徑並帶回選項 MIR／MIR 專案；
//	          給 agent 的第二個提示含路徑與鍵名、不含 MIR 專案；沒有標示唯讀的 sync_projects 不被呼叫，options_note 說明原因
//
// spectra-scenario: todo-connector-params / Paths come from the real result
// spectra-scenario: todo-connector-params / Shape carries no values
// spectra-scenario: todo-connector-params / Tool that may write is not called
func Test_TodoConnectorParams_SuggestSamplesTheOptionsSource(t *testing.T) {
	verifies(t, "todo-connector-params", "AI suggestion samples read-only option sources")

	mcp := harness.NewFakeMCP(t)
	object := map[string]any{"type": "object", "properties": map[string]any{}}
	mcp.SetTools([]map[string]any{
		{"name": "create_task", "description": "建立工作", "inputSchema": object},
		{"name": "list_projects", "description": "列出專案", "inputSchema": object},
		{"name": "sync_projects", "description": "同步專案", "inputSchema": object},
	})
	mcp.SetScripts([]harness.MCPToolScript{
		{Match: "list_projects", ResultJSON: map[string]any{"result": map[string]any{"items": []any{map[string]any{"key": "MIR", "title": "MIR 專案"}}}}},
		{Match: "sync_projects", Text: "synced"},
	})
	ctx, inst := startSyncInstance(t)
	suggest := func(source string) map[string]any {
		t.Helper()
		inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{
			harness.ConnectorOptionsPathsReplyRule(`{"list_path":"result.items","value_path":"key","label_path":"title"}`),
			harness.ConnectorSuggestReplyRule(fmt.Sprintf(sampledSuggestion, source)),
			pingRule(),
		}})
		return inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/suggest", map[string]any{"url": mcp.URL(), "token": "secret-abcd"}).DecodeObject(t)
	}
	projectOf := func(body map[string]any) map[string]any {
		t.Helper()
		params, _ := body["params"].([]any)
		if len(params) != 1 {
			t.Fatalf("params = %v", body["params"])
		}
		project, _ := params[0].(map[string]any)
		return project
	}

	project := projectOf(suggest("list_projects"))

	source, _ := project["options_source"].(map[string]any)
	if source["list_path"] != "result.items" || source["value_path"] != "key" || source["label_path"] != "title" || project["options_note"] != nil {
		t.Fatalf("project = %v", project)
	}
	options, _ := project["options"].([]any)
	if option, _ := options[0].(map[string]any); len(options) != 1 || option["value"] != "MIR" || option["label"] != "MIR 專案" {
		t.Fatalf("options = %v", project["options"])
	}
	if calls := mcp.ListCallsNamed("list_projects"); len(calls) != 1 || calls[0].Arguments["archived"] != false {
		t.Fatalf("list_projects calls = %v", calls)
	}
	var prompts []string
	for _, prompt := range inst.Agent.ListPrompts() {
		if strings.Contains(prompt, harness.ConnectorOptionsPathsPromptMarker) {
			prompts = append(prompts, prompt)
		}
	}
	if len(prompts) != 1 || !strings.Contains(prompts[0], "result.items") || !strings.Contains(prompts[0], "title") || strings.Contains(prompts[0], "MIR") {
		t.Fatalf("paths prompts = %q", prompts)
	}

	unmarked := projectOf(suggest("sync_projects"))

	if unmarked["options_note"] != "工具未標示唯讀，未試抓" || unmarked["options"] != nil || len(mcp.ListCallsNamed("sync_projects")) != 0 {
		t.Fatalf("unmarked = %v, sync_projects calls %v", unmarked, mcp.ListCallsNamed("sync_projects"))
	}
}

// Feature: 連接器參數選項
//
//	Scenario: 存檔前用對話框的網址與選項來源抓選項：回整理後的選項、外部失敗是 200 加 options_error、不建立連接器
//
//	對應 todo-connector-params Parameter options can be fetched before saving 的兩個情境
//
// spectra-scenario: todo-connector-params / Options appear before the first save
// spectra-scenario: todo-connector-params / Failed preview fetch
func Test_TodoConnectorParams_OptionsCanBeFetchedBeforeSaving(t *testing.T) {
	verifies(t, "todo-connector-params", "Parameter options can be fetched before saving")

	mcp := harness.NewFakeMCP(t)
	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", ResultJSON: projectList(3)}, harness.DefaultCreateScript()})
	ctx, inst := startSyncInstance(t)
	request := map[string]any{"url": mcp.URL(), "token": extMCPToken, "options_source": projectParam("list_projects")["options_source"]}

	preview := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/options-preview", request).DecodeObject(t)
	if len(optionValues(t, preview)) != 3 || preview["options_error"] != nil {
		t.Fatalf("preview = %v", preview)
	}
	if call := mcp.WaitCall(t, "list_projects", eventTimeout); call.Arguments["archived"] != false || !strings.Contains(call.Auth, extMCPToken) {
		t.Fatalf("list_projects call = %+v", call)
	}

	mcp.SetScripts([]harness.MCPToolScript{{Match: "list_projects", IsError: true, Text: "project service down"}, harness.DefaultCreateScript()})
	failed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/options-preview", request).DecodeObject(t)
	if message, _ := failed["options_error"].(string); !strings.Contains(message, "project service down") || strings.Contains(message, extMCPToken) || len(optionValues(t, failed)) != 0 {
		t.Fatalf("failed preview = %v", failed)
	}

	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/todo-connectors/options-preview", map[string]any{"url": "ftp://x", "options_source": request["options_source"]})
	listed := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-connectors", nil).DecodeObject(t)
	if connectors, _ := listed["connectors"].([]any); len(connectors) != 0 {
		t.Fatalf("connectors after the previews = %v", connectors)
	}
}

// Feature: 試推一筆
//
//	Scenario: 範例待辦的參數值依序取 params、預設值、空白；必填仍空白回 400 列出顯示名稱且不呼叫外部服務
//
//	對應 todo-connector-params Test push saves the dialog and uses parameter values 的三個情境
//
// spectra-scenario: todo-connector-params / Test push uses the default
// spectra-scenario: todo-connector-params / Value chosen in the confirmation
// spectra-scenario: todo-connector-params / Missing required parameter
func Test_TodoConnectorParams_TestPushUsesParameterValues(t *testing.T) {
	verifies(t, "todo-connector-params", "Test push saves the dialog and uses parameter values")

	mcp := harness.NewFakeMCP(t)
	mcp.SetScripts([]harness.MCPToolScript{harness.DefaultCreateScript()})
	ctx, inst := startSyncInstance(t)

	body := connectorPayload("Notion", mcp.URL(), extMCPToken, "create_task")
	body["create_args"] = map[string]any{"name": "{{title}}", "project": "{{param.project}}", "status": "{{status}}"}
	body["params"] = []any{map[string]any{"name": "project", "label": "專案", "description": "", "required": true, "default": "MIR"}}
	id := createConnector(ctx, t, inst, body)
	path := "/api/todo-connectors/" + itoa(id) + "/test-push"

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, path, map[string]any{})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, path, map[string]any{"params": map[string]any{"project": "TOP"}})
	calls := mcp.ListCallsNamed("create_task")
	if len(calls) != 2 || calls[0].Arguments["project"] != "MIR" || calls[1].Arguments["project"] != "TOP" {
		t.Fatalf("create_task calls = %+v", calls)
	}

	required := connectorPayload("Notion 必填", mcp.URL(), extMCPToken, "create_task")
	required["create_args"] = body["create_args"]
	required["params"] = []any{map[string]any{"name": "project", "label": "專案", "description": "", "required": true, "default": nil}}
	requiredID := createConnector(ctx, t, inst, required)
	refused := inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/todo-connectors/"+itoa(requiredID)+"/test-push", map[string]any{}).DecodeObject(t)
	if message, _ := refused["error"].(string); !strings.Contains(message, "專案") || len(mcp.ListCallsNamed("create_task")) != 2 {
		t.Fatalf("refused = %v, create_task calls = %d", refused, len(mcp.ListCallsNamed("create_task")))
	}
}
