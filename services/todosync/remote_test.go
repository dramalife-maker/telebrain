package todosync_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/services/todosync"
)

// externalMCP is a Streamable HTTP MCP server that answers every request with one JSON body, like the servers
// connectors point at; it records the Authorization header of each request.
type externalMCP struct {
	server *httptest.Server

	mutex sync.Mutex
	auths []string
	calls []map[string]any
	// toolPages are the pages of tools/list; the cursor is the index of the next page.
	toolPages [][]map[string]any
	// callResult answers tools/call; the default is a text block with {"id":"EXT-1"}.
	callResult map[string]any
	// callError answers tools/call with a JSON-RPC error message.
	callError string
	// status, when non-zero, answers every request with that HTTP status.
	status int
	// hang makes tools/call wait until the request is cancelled.
	hang bool
}

func newExternalMCP(t *testing.T) *externalMCP {
	t.Helper()
	mcp := &externalMCP{toolPages: [][]map[string]any{{{"name": "create_task", "description": "make a task", "inputSchema": map[string]any{"type": "object"}}}}}
	mcp.server = httptest.NewServer(http.HandlerFunc(mcp.serve))
	t.Cleanup(mcp.server.Close)
	return mcp
}

func (mcp *externalMCP) url() string { return mcp.server.URL + "/mcp" }

func (mcp *externalMCP) authHeaders() []string {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	return append([]string(nil), mcp.auths...)
}

func (mcp *externalMCP) serve(writer http.ResponseWriter, request *http.Request) {
	body, _ := io.ReadAll(request.Body)
	mcp.mutex.Lock()
	mcp.auths = append(mcp.auths, request.Header.Get("Authorization"))
	status, hang, callResult, callError, pages := mcp.status, mcp.hang, mcp.callResult, mcp.callError, mcp.toolPages
	mcp.mutex.Unlock()
	if status != 0 {
		http.Error(writer, "refused with "+request.Header.Get("Authorization"), status)
		return
	}
	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params map[string]any  `json:"params"`
	}
	if json.Unmarshal(body, &message) != nil || message.Method == "" || len(message.ID) == 0 {
		writer.WriteHeader(http.StatusAccepted)
		return
	}
	var result any
	switch message.Method {
	case "initialize":
		writer.Header().Set("Mcp-Session-Id", "session-1")
		result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "external", "version": "0"}}
	case "tools/list":
		page := 0
		if cursor, _ := message.Params["cursor"].(string); cursor != "" {
			for index := range pages {
				if cursor == string(rune('a'+index)) {
					page = index
				}
			}
		}
		listed := map[string]any{"tools": pages[page]}
		if page+1 < len(pages) {
			listed["nextCursor"] = string(rune('a' + page + 1))
		}
		result = listed
	case "tools/call":
		mcp.mutex.Lock()
		mcp.calls = append(mcp.calls, message.Params)
		mcp.mutex.Unlock()
		if hang {
			<-request.Context().Done()
			return
		}
		if callError != "" {
			encoded, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": message.ID, "error": map[string]any{"code": -32000, "message": callError}})
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write(encoded)
			return
		}
		if callResult == nil {
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": `{"id":"EXT-1"}`}}}
		} else {
			result = callResult
		}
	default:
		result = map[string]any{}
	}
	encoded, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": result})
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(encoded)
}

// Feature: 外部 MCP 用戶端
//
//	Scenario: 列出工具時帶出 annotations 的 readOnlyHint 與 destructiveHint
//	  Given 三個工具：readOnlyHint 為真、destructiveHint 為假、沒有 annotations
//	  When 列出工具
//	  Then 前兩者帶出對應的提示，第三個是 false 與 nil
func Test_Remote_ListTools_ReadsTheAnnotations(t *testing.T) {
	mcp := newExternalMCP(t)
	mcp.toolPages = [][]map[string]any{{
		{"name": "reader", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"readOnlyHint": true}},
		{"name": "gentle", "inputSchema": map[string]any{"type": "object"}, "annotations": map[string]any{"destructiveHint": false}},
		{"name": "plain", "inputSchema": map[string]any{"type": "object"}},
	}}

	tools, err := todosync.NewRemote(0).ListTools(t.Context(), mcp.url(), "")

	if err != nil || len(tools) != 3 {
		t.Fatalf("tools %+v, err %v", tools, err)
	}
	if !tools[0].ReadOnlyHint || tools[0].DestructiveHint != nil {
		t.Errorf("reader %+v", tools[0])
	}
	if tools[1].ReadOnlyHint || tools[1].DestructiveHint == nil || *tools[1].DestructiveHint {
		t.Errorf("gentle %+v", tools[1])
	}
	if tools[2].ReadOnlyHint || tools[2].DestructiveHint != nil {
		t.Errorf("plain %+v", tools[2])
	}
}

// Feature: 外部 MCP 用戶端
//
//	Scenario: 列出工具（含分頁）並以 Bearer token 驗證；沒有 token 時不帶 Authorization（go-todo-sync: Connector and parameter parity）
//	  Given 兩頁工具的外部 MCP 伺服器
//	  When 帶 token 與不帶 token 各列一次
//	  Then 兩頁的工具都在，名稱、說明與輸入 schema 帶出；請求帶「Bearer secret-abcd」，沒有 token 的那次沒有 Authorization
func Test_Remote_ListTools_PagesAndAuthenticates(t *testing.T) {
	mcp := newExternalMCP(t)
	mcp.toolPages = [][]map[string]any{
		{{"name": "create_task", "description": "make a task", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string"}}}}},
		{{"name": "update_task", "inputSchema": map[string]any{"type": "object"}}},
	}
	remote := todosync.NewRemote(0)

	tools, err := remote.ListTools(t.Context(), mcp.url(), "secret-abcd")
	authed := mcp.authHeaders()
	_, anonymousErr := remote.ListTools(t.Context(), mcp.url(), "")

	anonymous := mcp.authHeaders()[len(authed):]
	if err != nil || anonymousErr != nil || len(tools) != 2 || tools[0].Name != "create_task" || tools[0].Description == nil || *tools[0].Description != "make a task" ||
		tools[1].Name != "update_task" || tools[1].Description != nil {
		t.Fatalf("tools %+v, err %v %v", tools, err, anonymousErr)
	}
	schema, _ := tools[0].InputSchema.(map[string]any)
	if schema["type"] != "object" {
		t.Fatalf("schema = %v", tools[0].InputSchema)
	}
	for _, header := range authed {
		if header != "Bearer secret-abcd" {
			t.Fatalf("authorization of a request with a token: %v", authed)
		}
	}
	for _, header := range anonymous {
		if header != "" {
			t.Fatalf("authorization of a request without a token: %v", anonymous)
		}
	}
}

// Feature: 外部 MCP 用戶端
//
//	Scenario: 呼叫工具取回文字、結構化內容與錯誤旗標，參數原樣送出（go-todo-sync: Sync engine parity）
//	  Given 回文字區塊的伺服器、回結構化內容的伺服器、回 isError 的伺服器
//	  When 以 {"name":"報價","n":3,"none":null} 呼叫 create_task
//	  Then 文字相符且最多 500 字；結構化內容帶出；isError 為真；伺服器收到的工具名稱與參數相同
func Test_Remote_CallTool_ReturnsContent(t *testing.T) {
	mcp := newExternalMCP(t)
	remote := todosync.NewRemote(0)
	arguments := map[string]any{"name": "報價", "n": json.Number("3"), "none": nil}

	plain, plainErr := remote.CallTool(t.Context(), mcp.url(), "secret-abcd", "create_task", arguments)
	mcp.mutex.Lock()
	mcp.callResult = map[string]any{"content": []any{map[string]any{"type": "text", "text": strings.Repeat("字", 600)}}, "structuredContent": map[string]any{"data": map[string]any{"id": 15}}}
	mcp.mutex.Unlock()
	structured, structuredErr := remote.CallTool(t.Context(), mcp.url(), "secret-abcd", "create_task", arguments)
	mcp.mutex.Lock()
	mcp.callResult = map[string]any{"content": []any{map[string]any{"type": "text", "text": "壞了"}}, "isError": true}
	mcp.mutex.Unlock()
	failed, failedErr := remote.CallTool(t.Context(), mcp.url(), "secret-abcd", "create_task", arguments)

	mcp.mutex.Lock()
	first := mcp.calls[0]
	mcp.mutex.Unlock()
	sent, _ := first["arguments"].(map[string]any)
	if plainErr != nil || plain.Text != `{"id":"EXT-1"}` || plain.IsError || structuredErr != nil || len([]rune(structured.Text)) != 500 || failedErr != nil || !failed.IsError || failed.Text != "壞了" {
		t.Fatalf("plain %+v (%v), structured %+v (%v), failed %+v (%v)", plain, plainErr, structured, structuredErr, failed, failedErr)
	}
	data, _ := structured.Structured.(map[string]any)["data"].(map[string]any)
	if first["name"] != "create_task" || sent["name"] != "報價" || sent["n"] != float64(3) || len(data) != 1 {
		t.Fatalf("call %v, structured %v", first, structured.Structured)
	}
}

// Feature: 外部 MCP 用戶端
//
//	Scenario: 失敗的訊息不含 token，逾時有固定訊息，連不上有錯誤（go-todo-sync: Sync writes are safe under concurrency）
//	  Given 回 401 並把 Authorization 寫進內容的伺服器、回 JSON-RPC 錯誤並帶 token 的伺服器、卡住不回的伺服器、關掉的伺服器
//	  When 以 token secret-abcd 呼叫
//	  Then 每個錯誤都不含「secret-abcd」；卡住的是「外部 MCP 逾時」；關掉的伺服器回錯誤
func Test_Remote_Failures_DoNotCarryTheToken(t *testing.T) {
	remote := todosync.NewRemote(300 * time.Millisecond)
	unauthorized := newExternalMCP(t)
	unauthorized.status = http.StatusUnauthorized
	rpcError := newExternalMCP(t)
	rpcError.callError = "bad token secret-abcd"
	hanging := newExternalMCP(t)
	hanging.hang = true
	closed := newExternalMCP(t)
	closed.server.Close()
	cases := map[string]func() error{
		"http 401": func() error { _, err := remote.ListTools(t.Context(), unauthorized.url(), "secret-abcd"); return err },
		"rpc error": func() error {
			_, err := remote.CallTool(t.Context(), rpcError.url(), "secret-abcd", "create_task", map[string]any{})
			return err
		},
		"timeout": func() error {
			_, err := remote.CallTool(t.Context(), hanging.url(), "secret-abcd", "create_task", map[string]any{})
			return err
		},
		"closed": func() error { _, err := remote.ListTools(t.Context(), closed.url(), "secret-abcd"); return err },
	}

	for name, call := range cases {
		err := call()
		if err == nil || strings.Contains(err.Error(), "secret-abcd") {
			t.Errorf("%s: err = %v", name, err)
		}
		if name == "timeout" && (err == nil || err.Error() != "外部 MCP 逾時") {
			t.Errorf("timeout: err = %v", err)
		}
	}
}
