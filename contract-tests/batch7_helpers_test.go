package contracttests

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/harness"
)

const (
	extMCPToken       = "secret-abcd"
	docNoticePrefix   = "[使用者上傳了檔案："
	photoNoticePrefix = "[使用者上傳了圖片："
	photoNoticeSuffix = "（可以直接讀取這個檔案查看圖片）]"
	docFailNotice     = "[附件下載失敗，agent 看不到這份檔案]"
)

// connectorStatusMap is the status_map body Rust tests use.
func connectorStatusMap() map[string]any {
	return map[string]any{
		"open": "未開始", "doing": "進行中", "done": "已完成", "cancelled": nil,
	}
}

// enableTodoSync turns features.todo_sync on through the settings API; the change takes effect without an apply.
func enableTodoSync(ctx context.Context, t *testing.T, inst *harness.Instance) {
	t.Helper()
	config := loadConfigObject(ctx, t, inst)
	config["features"] = map[string]any{"todo_sync": true}
	inst.Console.Expect(ctx, t, http.StatusOK, http.MethodPut, "/settings/api/config", config)
}

// startSyncInstance is startInstance with the external todo sync turned on.
func startSyncInstance(t *testing.T) (context.Context, *harness.Instance) {
	t.Helper()
	ctx, inst := startInstance(t)
	enableTodoSync(ctx, t, inst)
	return ctx, inst
}

// connectorPayload builds a POST /api/todo-connectors body.
func connectorPayload(name, url, token, createTool string) map[string]any {
	return map[string]any{
		"name": name, "enabled": true, "url": url, "token": token,
		"create_tool": createTool,
		"create_args": map[string]any{"name": "{{title}}", "status": "{{status}}"},
		"id_path":     "id",
		"update_tool": "update_task",
		"update_args": map[string]any{"task_id": "{{external_id}}", "status": "{{status}}"},
		"status_map":  connectorStatusMap(),
	}
}

// createConnector posts a connector and returns its id (HTTP 201).
func createConnector(ctx context.Context, t *testing.T, inst *harness.Instance, body map[string]any) int64 {
	t.Helper()
	created := inst.Console.Expect(ctx, t, http.StatusCreated, http.MethodPost, "/api/todo-connectors", body).DecodeObject(t)
	if created["ok"] != true {
		t.Fatalf("create connector: %v", created)
	}
	return int64(readNumber(t, created, "id"))
}

// listConnectors returns GET /api/todo-connectors connectors array.
func listConnectors(ctx context.Context, t *testing.T, inst *harness.Instance) []map[string]any {
	t.Helper()
	body := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-connectors", nil).DecodeObject(t)
	var connectors []map[string]any
	for _, element := range readList(t, body, "connectors") {
		if connector, ok := element.(map[string]any); ok {
			connectors = append(connectors, connector)
		}
	}
	return connectors
}

// findConnector returns the connector with id, or fails.
func findConnector(ctx context.Context, t *testing.T, inst *harness.Instance, id int64) map[string]any {
	t.Helper()
	for _, connector := range listConnectors(ctx, t, inst) {
		if int64(readNumber(t, connector, "id")) == id {
			return connector
		}
	}
	t.Fatalf("connector %d not found", id)
	return nil
}

// patchSyncSettings patches /api/todo-sync/settings.
func patchSyncSettings(ctx context.Context, t *testing.T, inst *harness.Instance, wantStatus int, body map[string]any) map[string]any {
	t.Helper()
	return inst.Console.Expect(ctx, t, wantStatus, http.MethodPatch, "/api/todo-sync/settings", body).DecodeObject(t)
}

// runTodoSync posts /api/todo-sync/run and waits until status says not running (or timeout).
func runTodoSync(ctx context.Context, t *testing.T, inst *harness.Instance) {
	t.Helper()
	inst.Console.Expect(ctx, t, http.StatusAccepted, http.MethodPost, "/api/todo-sync/run", nil)
	harness.Eventually(t, eventTimeout, "todo sync idle", func() bool {
		status := inst.Console.Expect(ctx, t, http.StatusOK, http.MethodGet, "/api/todo-sync/status", nil).DecodeObject(t)
		running, _ := status["running"].(bool)
		return !running
	})
}

// waitStoredDocument waits until the session workdir has a .brain/temp file prefixed with messageID.
func waitStoredDocument(t *testing.T, inst *harness.Instance, messageID int64, fileName string) string {
	t.Helper()
	wantName := strconv.FormatInt(messageID, 10) + "_" + fileName
	var found string
	harness.Eventually(t, eventTimeout, "stored document "+wantName, func() bool {
		path := filepath.Join(brainWorkdir(inst), ".brain", "temp", wantName)
		if _, err := os.Stat(path); err == nil {
			found = path
			return true
		}
		// Project-bound sessions store under project/.brain/temp.
		entries, _ := os.ReadDir(filepath.Join(inst.Dir, "projects"))
		for _, entry := range entries {
			path = filepath.Join(inst.Dir, "projects", entry.Name(), ".brain", "temp", wantName)
			if _, err := os.Stat(path); err == nil {
				found = path
				return true
			}
		}
		return false
	})
	return found
}

// dbContains reports whether telebrain.db (+wal) contains substring.
func dbContains(inst *harness.Instance, substring string) bool {
	return inst.AuditLogContains(substring) // same byte-scan of DB files
}

// waitAgentPromptContaining waits for a prompt that contains substring.
func waitAgentPromptContaining(t *testing.T, inst *harness.Instance, substring string) string {
	t.Helper()
	return inst.Agent.WaitPrompt(t, substring, eventTimeout)
}

// createTodoType posts a todo type and returns its id.
func createTodoType(ctx context.Context, t *testing.T, inst *harness.Instance, name string) int64 {
	t.Helper()
	created := inst.Console.Expect(ctx, t, http.StatusCreated, http.MethodPost, "/api/todo-types", map[string]any{
		"name": name,
	}).DecodeObject(t)
	return int64(readNumber(t, created, "id"))
}

// setRetentionHours mutates brain.doc_download_retention_hours via settings config.
func setRetentionHours(hours int) func(map[string]any) {
	return func(config map[string]any) {
		brain, _ := config["brain"].(map[string]any)
		if brain == nil {
			brain = map[string]any{}
			config["brain"] = brain
		}
		brain["doc_download_retention_hours"] = hours
	}
}

// sleepBrief is a short pause used only when a sync run needs the server to settle.
func sleepBrief() { time.Sleep(200 * time.Millisecond) }

// encodedBodyHas reports whether response body contains needle.
func encodedBodyHas(body []byte, needle string) bool {
	return strings.Contains(string(body), needle)
}

// storedAttachment is the absolute path a notice names for the stored file of that name.
func storedAttachment(inst *harness.Instance, name string) string {
	return filepath.Join(brainWorkdir(inst), ".brain", "temp", name)
}
