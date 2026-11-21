package harness

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// MCPToolCall is one tools/call the fake external MCP server recorded.
type MCPToolCall struct {
	Name      string
	Arguments map[string]any
	Auth      string
}

// MCPToolScript decides how a tools/call is answered.
type MCPToolScript struct {
	// Match is a tool name; empty matches every call.
	Match string
	// Text is returned as a text content block; ResultJSON overrides Text when set.
	Text       string
	ResultJSON map[string]any
	IsError    bool
	// HTTPError, when non-zero, makes the server respond with that status and no JSON-RPC body.
	HTTPError int
}

// FakeMCP is a Streamable HTTP MCP server on loopback for external connectors.
type FakeMCP struct {
	server   *http.Server
	listener net.Listener

	mutex       sync.Mutex
	tools       []map[string]any
	scripts     []MCPToolScript
	calls       []MCPToolCall
	auths       []string
	requireAuth string
}

// NewFakeMCP starts the server and stops it when the test ends.
func NewFakeMCP(t testing.TB) *FakeMCP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for fake mcp: %v", err)
	}
	mcp := &FakeMCP{
		listener: listener,
		tools: []map[string]any{{
			"name":        "create_task",
			"description": "create a task",
			"inputSchema": map[string]any{"type": "object"},
		}, {
			"name":        "update_task",
			"description": "update a task",
			"inputSchema": map[string]any{"type": "object"},
		}},
	}
	mcp.server = &http.Server{Handler: http.HandlerFunc(mcp.serveHTTP), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = mcp.server.Serve(listener) }()
	t.Cleanup(mcp.Close)
	return mcp
}

// URL is the MCP endpoint (…/mcp) for connector configuration.
func (mcp *FakeMCP) URL() string {
	return "http://" + mcp.listener.Addr().String() + "/mcp"
}

// Close stops the server.
func (mcp *FakeMCP) Close() { _ = mcp.server.Close() }

// SetTools replaces the tools/list payload.
func (mcp *FakeMCP) SetTools(tools []map[string]any) {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	mcp.tools = append([]map[string]any(nil), tools...)
}

// SetScripts replaces the tools/call scripts; first Match wins.
func (mcp *FakeMCP) SetScripts(scripts []MCPToolScript) {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	mcp.scripts = append([]MCPToolScript(nil), scripts...)
}

// RequireAuth records that Authorization must equal value (or contain it); empty disables the check.
func (mcp *FakeMCP) RequireAuth(value string) {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	mcp.requireAuth = value
}

// ListCalls returns recorded tools/call invocations in order.
func (mcp *FakeMCP) ListCalls() []MCPToolCall {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	return append([]MCPToolCall(nil), mcp.calls...)
}

// ListCallsNamed returns tools/call records for name.
func (mcp *FakeMCP) ListCallsNamed(name string) []MCPToolCall {
	var matching []MCPToolCall
	for _, call := range mcp.ListCalls() {
		if call.Name == name {
			matching = append(matching, call)
		}
	}
	return matching
}

// WaitCall waits until a tools/call for name is recorded.
func (mcp *FakeMCP) WaitCall(t testing.TB, name string, timeout time.Duration) MCPToolCall {
	t.Helper()
	var found MCPToolCall
	Eventually(t, timeout, "mcp call "+name, func() bool {
		for _, call := range mcp.ListCallsNamed(name) {
			found = call
			return true
		}
		return false
	})
	return found
}

// AuthHeaders returns Authorization values seen on requests.
func (mcp *FakeMCP) AuthHeaders() []string {
	mcp.mutex.Lock()
	defer mcp.mutex.Unlock()
	return append([]string(nil), mcp.auths...)
}

func (mcp *FakeMCP) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	if !strings.HasSuffix(request.URL.Path, "/mcp") && request.URL.Path != "/mcp" {
		http.NotFound(writer, request)
		return
	}
	body, _ := io.ReadAll(request.Body)
	auth := request.Header.Get("Authorization")
	mcp.mutex.Lock()
	mcp.auths = append(mcp.auths, auth)
	required := mcp.requireAuth
	mcp.mutex.Unlock()
	if required != "" && !strings.Contains(auth, required) {
		http.Error(writer, "unauthorized", http.StatusUnauthorized)
		return
	}

	var message struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params map[string]any  `json:"params"`
	}
	if json.Unmarshal(body, &message) != nil || message.Method == "" {
		if len(message.ID) == 0 {
			writer.WriteHeader(http.StatusAccepted)
			return
		}
		http.Error(writer, "bad request", http.StatusBadRequest)
		return
	}
	if len(message.ID) == 0 {
		writer.WriteHeader(http.StatusAccepted)
		return
	}

	var result any
	switch message.Method {
	case "initialize":
		writer.Header().Set("Mcp-Session-Id", "fake-mcp-session")
		result = map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "fake-external-mcp", "version": "0"},
		}
	case "tools/list":
		mcp.mutex.Lock()
		tools := append([]map[string]any(nil), mcp.tools...)
		mcp.mutex.Unlock()
		result = map[string]any{"tools": tools}
	case "tools/call":
		name, _ := message.Params["name"].(string)
		arguments, _ := message.Params["arguments"].(map[string]any)
		if arguments == nil {
			arguments = map[string]any{}
		}
		mcp.mutex.Lock()
		mcp.calls = append(mcp.calls, MCPToolCall{Name: name, Arguments: arguments, Auth: auth})
		script := mcp.selectScript(name)
		mcp.mutex.Unlock()
		if script.HTTPError != 0 {
			http.Error(writer, "forced error", script.HTTPError)
			return
		}
		text := script.Text
		if script.ResultJSON != nil {
			encoded, _ := json.Marshal(script.ResultJSON)
			text = string(encoded)
		}
		if text == "" && !script.IsError {
			text = `{"id":"EXT-1"}`
		}
		result = map[string]any{
			"content": []any{map[string]any{"type": "text", "text": text}},
			"isError": script.IsError,
		}
	default:
		result = map[string]any{}
	}
	encoded, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": message.ID, "result": result})
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(encoded)
}

func (mcp *FakeMCP) selectScript(toolName string) MCPToolScript {
	for _, script := range mcp.scripts {
		if script.Match == "" || script.Match == toolName {
			return script
		}
	}
	return MCPToolScript{Text: `{"id":"EXT-1"}`}
}

// DefaultCreateScript returns EXT-1 for create_task.
func DefaultCreateScript() MCPToolScript {
	return MCPToolScript{Match: "create_task", ResultJSON: map[string]any{"id": "EXT-1"}}
}
