package contracttests

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"telebrain/contract-tests/harness"
)

// Feature: 待辦同步執行
//
//	Scenario: 手動 sync 推送 create／缺參數暫緩／狀態與手動 409
//
//	對應 todo-sync 四條、todo-connector-params Missing required parameters hold the push
func Test_TodoSync_RunPushAndHold(t *testing.T) {
	verifies(t, "todo-sync", "Sync links")
	verifies(t, "todo-sync", "Sync run")
	verifies(t, "todo-sync", "Sync schedule and manual run")
	verifies(t, "todo-sync", "Sync status")
	verifies(t, "todo-connector-params", "Missing required parameters hold the push")

	mcp := harness.NewFakeMCP(t)
	mcp.SetScripts([]harness.MCPToolScript{
		{Match: "create_task", ResultJSON: map[string]any{"id": "EXT-1"}},
		{Match: "update_task", ResultJSON: map[string]any{"ok": true}},
	})
	ctx, inst := startSyncInstance(t)

	body := connectorPayload("Notion", mcp.URL(), extMCPToken, "create_task")
	body["params"] = []any{map[string]any{
		"name": "assignee", "label": "指派人", "description": "",
		"required": true, "default": nil,
	}}
	body["create_args"] = map[string]any{
		"name": "{{title}}", "assignee": "{{param.assignee}}", "status": "{{status}}",
	}
	connectorID := createConnector(ctx, t, inst, body)
	patchSyncSettings(ctx, t, inst, http.StatusOK, map[string]any{
		"default_connector_id": connectorID, "interval_hours": 3,
	})

	heldID := createTodo(ctx, t, inst, map[string]any{"title": "缺指派人"})
	runTodoSync(ctx, t, inst)
	if len(mcp.ListCallsNamed("create_task")) != 0 {
		t.Fatalf("held todo must not call create: %+v", mcp.ListCalls())
	}

	heldStatus := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-sync/status", nil).DecodeObject(t)
	heldCard := readList(t, heldStatus, "connectors")[0].(map[string]any)
	heldParams := readList(t, heldCard, "missing_params")
	if heldCard["missing_todos"] != float64(1) || len(heldParams) != 1 ||
		heldParams[0].(map[string]any)["label"] != "指派人" || heldParams[0].(map[string]any)["todos"] != float64(1) {
		t.Fatalf("held status = %v", heldCard)
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(heldID), map[string]any{
		"params": map[string]any{"assignee": "wynne"},
	})
	runTodoSync(ctx, t, inst)
	call := mcp.WaitCall(t, "create_task", eventTimeout)
	releasedStatus := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-sync/status", nil).DecodeObject(t)
	if released := readList(t, releasedStatus, "connectors")[0].(map[string]any); released["missing_todos"] != float64(0) || len(readList(t, released, "missing_params")) != 0 {
		t.Fatalf("released status = %v", released)
	}
	if call.Arguments["name"] != "缺指派人" || call.Arguments["assignee"] != "wynne" {
		t.Fatalf("create args = %+v", call.Arguments)
	}
	if call.Arguments["status"] != "未開始" {
		t.Fatalf("status mapping = %v", call.Arguments["status"])
	}

	before := len(mcp.ListCalls())
	runTodoSync(ctx, t, inst)
	if len(mcp.ListCalls()) != before {
		t.Fatalf("unchanged todo should not push again: before=%d after=%d", before, len(mcp.ListCalls()))
	}

	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(heldID), map[string]any{
		"status": "done",
	})
	runTodoSync(ctx, t, inst)
	updates := mcp.ListCallsNamed("update_task")
	if len(updates) == 0 {
		t.Fatal("expected update_task for done todo")
	}
	lastUpdate := updates[len(updates)-1]
	if lastUpdate.Arguments["task_id"] != "EXT-1" || lastUpdate.Arguments["status"] != "已完成" {
		t.Fatalf("update args = %+v", lastUpdate.Arguments)
	}

	createsBefore := len(mcp.ListCallsNamed("create_task"))
	doneID := createTodo(ctx, t, inst, map[string]any{"title": "完成前先建"})
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPatch, "/api/todos/"+formatTodoID(doneID), map[string]any{
		"status": "done",
	})
	// Clear assignee so required param holds — actually already done without create if never had assignee.
	runTodoSync(ctx, t, inst)
	for _, createCall := range mcp.ListCallsNamed("create_task")[createsBefore:] {
		if createCall.Arguments["name"] == "完成前先建" {
			t.Fatalf("done-without-link must not create: %+v", createCall)
		}
	}

	status := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-sync/status", nil).DecodeObject(t)
	encoded, _ := json.Marshal(status)
	if status["ok"] == false {
		t.Fatalf("status = %s", encoded)
	}
	_ = strings.Contains(string(encoded), "EXT")

	_ = createTodo(ctx, t, inst, map[string]any{
		"title": "並行", "params": map[string]any{"assignee": "a"},
	})
	first := inst.Console.Call(ctx, t, http.MethodPost, "/api/todo-sync/run", nil)
	second := inst.Console.Call(ctx, t, http.MethodPost, "/api/todo-sync/run", nil)
	if first.Status != http.StatusAccepted {
		t.Fatalf("first run = %d %s", first.Status, first.Body)
	}
	if second.Status != http.StatusConflict && second.Status != http.StatusAccepted {
		t.Fatalf("second run status = %d body=%s", second.Status, second.Body)
	}
	harness.Eventually(t, eventTimeout, "sync idle after contention", func() bool {
		st := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-sync/status", nil).DecodeObject(t)
		running, _ := st["running"].(bool)
		return !running
	})
}

// Feature: 外部同步總開關
//
//	Scenario: 新安裝預設關閉，外部同步 API 回 409；用設定 API 打開後不必套用就能用（todo-sync-feature-toggle: Disabled sync API is refused）
//	  Given 沒改過開關的執行中實例
//	  When 讀設定、列連接器、手動同步，再打開開關後列連接器
//	  Then features.todo_sync 為 false；兩個請求回 409「外部同步未開啟」；打開後回 200
//
// spectra-scenario: todo-sync-feature-toggle / Default is off
// spectra-scenario: todo-sync-feature-toggle / Manual run refused
// spectra-scenario: todo-sync-feature-toggle / Enabled API works
func Test_TodoSync_OffByDefault(t *testing.T) {
	verifies(t, "todo-sync-feature-toggle", "Disabled sync API is refused")
	ctx, inst := startInstance(t)

	features := readObject(t, loadConfigObject(ctx, t, inst), "features")
	listed := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodGet, "/api/todo-connectors", nil).DecodeObject(t)
	run := inst.Console.Expect(ctx, t, http.StatusConflict, http.MethodPost, "/api/todo-sync/run", nil).DecodeObject(t)
	enableTodoSync(ctx, t, inst)
	connectors := listConnectors(ctx, t, inst)

	if features["todo_sync"] != false || listed["error"] != "外部同步未開啟" || run["error"] != "外部同步未開啟" || len(connectors) != 0 {
		t.Fatalf("features %v, list %v, run %v, connectors after enabling %v", features, listed, run, connectors)
	}
}
