package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"telebrain/domain/relay"
	"telebrain/domain/todo"
)

// post sends one JSON-RPC request to handler and returns the response body.
func post(t *testing.T, handler http.Handler, body string) string {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	response := recorder.Result()
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status %d: %s", response.StatusCode, content)
	}
	return string(content)
}

// Feature: MCP 待辦工具端點
//
//	Scenario: 列出待辦工具與 send_message（go-todos-mcp-events: MCP todo tools parity）
//	  Given 組好待辦工具的 MCP handler
//	  When 送出 tools/list
//	  Then 回傳 send_message 與 mytodo_add、list、update、start、complete、completed、cancel、type_list
func Test_Handler_ListsTodoTools(t *testing.T) {
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, nil, nil, nil, nil)

	body := post(t, handler, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	var decoded struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	var names []string
	for _, tool := range decoded.Result.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	want := []string{"memory_add", "memory_get", "memory_list", "memory_remove", "memory_search", "memory_update", "mytodo_add", "mytodo_cancel", "mytodo_complete", "mytodo_completed", "mytodo_get", "mytodo_list", "mytodo_start", "mytodo_type_list", "mytodo_update", "schedule_add", "schedule_edit", "schedule_execute", "schedule_get", "schedule_list", "schedule_pause", "schedule_remove", "schedule_resume", "send_message"}
	if !slices.Equal(names, want) {
		t.Fatalf("tools = %v, want %v", names, want)
	}
}

// Feature: MCP 待辦工具端點
//
//	Scenario: 工具參數寬鬆接受數字識別碼（go-todos-mcp-events: MCP todo tools parity）
//	  Given 組好待辦工具的 MCP handler
//	  When tools/call mytodo_add 帶數字 chat_id，再以壞參數呼叫
//	  Then 前者回傳確認卡；後者回傳 isError 的結果
func Test_Handler_CallsTool_WithNumericChatID(t *testing.T) {
	fixture := newToolsFixture(t, todo.ConnectorCatalog{})
	handler := NewHandler(fixture.tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, nil, nil, nil, nil)

	added := post(t, handler, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mytodo_add","arguments":{"title":"買菜","chat_id":-1001}}}`)
	broken := post(t, handler, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"mytodo_complete","arguments":{"todo_id":"x"}}}`)

	row, err := fixture.todos.Get(context.Background(), 1)
	if !strings.Contains(added, "已新增待辦 T-1") || err != nil || row.SourceType == nil || *row.SourceType != "chat" {
		t.Fatalf("added: %s (row %+v, err %v)", added, row, err)
	}
	if !strings.Contains(broken, `"isError":true`) {
		t.Fatalf("broken: %s", broken)
	}
}

func newMemoryToolsOnly() *MemoryTools {
	tools, _, _ := newMemoryTools()
	return tools
}
