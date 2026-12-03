package contracttests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 待辦同步連接器
//
//	Scenario: 儲存／API／參數／路由／token 清除與預覽；brain MCP 參數工具
//
//	對應 todo-sync-connectors 六條、todo-connector-params（定義／placeholder／instruction／brain tools）
//
// spectra-scenario: todo-sync-connectors / Token is never returned
// spectra-scenario: todo-sync-connectors / Preview does not contact the server
// spectra-scenario: todo-sync-connectors / Unreachable server
// spectra-scenario: todo-sync-connectors / Unchanged URL reuses the stored token
// spectra-scenario: todo-sync-connectors / Changed URL does not carry the stored token
func Test_TodoConnectors_APIAndParams(t *testing.T) {
	verifies(t, "todo-sync-connectors", "Todo connector storage")
	verifies(t, "todo-sync-connectors", "Argument templates")
	verifies(t, "todo-sync-connectors", "External id extraction")
	verifies(t, "todo-sync-connectors", "Connector API")
	verifies(t, "todo-sync-connectors", "Connector routing configuration")
	verifies(t, "todo-sync-connectors", "Token cleared when the connector URL changes")
	verifies(t, "todo-connector-params", "Connector parameter definitions")
	verifies(t, "todo-connector-params", "Parameter placeholders and value resolution")
	verifies(t, "todo-connector-params", "Todo type instruction for the brain")
	verifies(t, "todo-connector-params", "Brain tools for connector parameters")

	mcp := harness.NewFakeMCP(t)
	mcp.SetScripts([]harness.MCPToolScript{harness.DefaultCreateScript()})
	ctx, inst := startSyncInstance(t)

	body := connectorPayload("Notion 工作", mcp.URL(), extMCPToken, "create_task")
	body["params"] = []any{map[string]any{
		"name": "project", "label": "專案", "description": "Notion 專案",
		"required": true, "default": "MIR",
	}}
	body["create_args"] = map[string]any{"name": "{{title}}", "project": "{{param.project}}", "status": "{{status}}"}
	id := createConnector(ctx, t, inst, body)

	listed := findConnector(ctx, t, inst, id)
	if listed["token_set"] != true {
		t.Fatalf("token_set = %v", listed["token_set"])
	}
	if hint, _ := listed["token_hint"].(string); hint != "abcd" {
		t.Fatalf("token_hint = %q", hint)
	}
	raw, _ := json.Marshal(listed)
	if strings.Contains(string(raw), extMCPToken) {
		t.Fatal("token must not appear in list response")
	}
	params, _ := listed["params"].([]any)
	if len(params) != 1 {
		t.Fatalf("params = %v", listed["params"])
	}

	bad := connectorPayload("bad", mcp.URL(), "tok", "create_task")
	bad["params"] = []any{map[string]any{
		"name": "Project-ID", "label": "x", "description": "", "required": false, "default": nil,
	}}
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/todo-connectors", bad)

	bad2 := connectorPayload("bad2", mcp.URL(), "tok", "create_task")
	bad2["create_args"] = map[string]any{"owner": "{{param.owner}}"}
	bad2["params"] = []any{}
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/todo-connectors", bad2)

	bad3 := connectorPayload("bad3", mcp.URL(), "tok", "create_task")
	bad3["create_args"] = map[string]any{"task_id": "{{external_id}}"}
	inst.Console.Expect(ctx, t, http.StatusBadRequest, http.MethodPost, "/api/todo-connectors", bad3)

	beforeCalls := len(mcp.ListCalls())
	preview := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost,
		"/api/todo-connectors/"+itoa(id)+"/preview", map[string]any{}).DecodeObject(t)
	if preview["ok"] != true {
		t.Fatalf("preview = %v", preview)
	}
	if len(mcp.ListCalls()) != beforeCalls {
		t.Fatal("preview must not call external MCP")
	}

	tools := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/tools", map[string]any{
		"url": mcp.URL(), "token": extMCPToken,
	}).DecodeObject(t)
	if tools["ok"] != true {
		t.Fatalf("tools = %v", tools)
	}

	inst.Console.Expect(ctx, t, http.StatusBadGateway, http.MethodPost, "/api/todo-connectors/tools", map[string]any{
		"url": "http://127.0.0.1:1/mcp", "token": "x",
	})

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/tools", map[string]any{
		"url": mcp.URL(), "id": id,
	})
	auths := mcp.AuthHeaders()
	if len(auths) == 0 || !strings.Contains(auths[len(auths)-1], extMCPToken) {
		t.Fatalf("unchanged URL should reuse token; auths=%v", auths)
	}
	other := harness.NewFakeMCP(t)
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPost, "/api/todo-connectors/tools", map[string]any{
		"url": other.URL(), "id": id,
	})
	for _, auth := range other.AuthHeaders() {
		if strings.Contains(auth, extMCPToken) {
			t.Fatalf("changed URL must not carry stored token: %v", other.AuthHeaders())
		}
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todo-connectors/"+itoa(id), map[string]any{
		"url": other.URL(),
	})
	if findConnector(ctx, t, inst, id)["token_set"] != false {
		t.Fatalf("token_set after URL change = %v", findConnector(ctx, t, inst, id)["token_set"])
	}

	id2 := createConnector(ctx, t, inst, connectorPayload("Notion 工作2", mcp.URL(), extMCPToken, "create_task"))
	patchSyncSettings(ctx, t, inst, http.StatusBadRequest, map[string]any{"interval_hours": 0})
	patchSyncSettings(ctx, t, inst, http.StatusOK, map[string]any{
		"default_connector_id": id2, "interval_hours": 3,
	})

	typeID := createTodoType(ctx, t, inst, "工作")
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todo-types/"+itoa(typeID), map[string]any{
		"connector_id":   id2,
		"ai_instruction": "專案一律填 MIR；指派人要先問使用者",
	})
	types := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-types", nil).DecodeObject(t)
	foundType := false
	for _, element := range readList(t, types, "types") {
		row, _ := element.(map[string]any)
		if row["name"] != "工作" {
			continue
		}
		foundType = true
		if row["ai_instruction"] != "專案一律填 MIR；指派人要先問使用者" {
			t.Fatalf("instruction = %v", row["ai_instruction"])
		}
		if int64(readNumber(t, row, "connector_id")) != id2 {
			t.Fatalf("connector_id = %v", row["connector_id"])
		}
	}
	if !foundType {
		t.Fatalf("type missing: %v", types)
	}

	client := inst.NewMCPClient(ctx, t)
	listedTypes := inst.CallTool(ctx, t, client, "mytodo_type_list", map[string]any{})
	if !strings.Contains(listedTypes, "工作") || !strings.Contains(listedTypes, "指派人要先問使用者") {
		t.Fatalf("mytodo_type_list = %q", listedTypes)
	}
	_ = inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{
		"title": "報價MCP", "type_name": "工作", "params": map[string]any{"assignee": "wynne"},
	})
	todoID := createTodo(ctx, t, inst, map[string]any{
		"title": "報價", "params": map[string]any{"assignee": "wynne", "project": "TOP"},
	})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(todoID), map[string]any{
		"params": map[string]any{"project": ""},
	})
	updated := findActiveTodo(ctx, t, inst, todoID)
	todoParams, _ := updated["params"].(map[string]any)
	if todoParams["assignee"] != "wynne" {
		t.Fatalf("after merge params = %v", todoParams)
	}
	if project, has := todoParams["project"]; has && project != "" {
		t.Fatalf("blank project should be deleted: %v", todoParams)
	}
}
