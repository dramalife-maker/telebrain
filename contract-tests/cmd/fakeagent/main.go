// Command fakeagent is an ACP agent over stdio that follows a script file.
//
// Flags (unknown arguments are ignored so profile-injected flags pass through):
//
//	--script <path>  JSON agentscript.Script, re-read on every prompt
//	--log <path>     JSONL agentscript.LogEntry file
//	--hold-script-ms <n>  keep the script file open n milliseconds each time it is read
//
// Without --script or --log the paths come from the environment variables FAKEAGENT_SCRIPT and FAKEAGENT_LOG, so
// the executable can stand in for an agent CLI that is started with only its default arguments.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"telebrain/contract-tests/internal/agentscript"
	"telebrain/contract-tests/internal/mcpclient"
)

const (
	stdinInitialBytes = 64 * 1024
	stdinMaxBytes     = 16 * 1024 * 1024
	toolCallTimeout   = 30 * time.Second
	permissionTimeout = 15 * time.Second

	errorCodeMethodNotFound = -32601
	errorCodeInternal       = -32603
)

var chatTagPattern = regexp.MustCompile(`\[chat_id=(-?\d+)`)

type rpcRequest struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  json.RawMessage `json:"error,omitempty"`
}

type mcpServer struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Headers []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
}

type agentSession struct {
	id        string
	cwd       string
	servers   []mcpServer
	mcpClient *mcpclient.Client
}

type fakeAgent struct {
	scriptPath string
	logPath    string
	// holdScript is how long the script file stays open while it is read.
	holdScript time.Duration

	stdout      *bufio.Writer
	stdoutMutex sync.Mutex

	sessionsMutex sync.Mutex
	sessions      map[string]*agentSession
	sessionCount  int

	pendingMutex sync.Mutex
	pending      map[string]chan rpcRequest
	nextID       atomic.Int64
}

func main() {
	agent := &fakeAgent{
		sessions: map[string]*agentSession{},
		pending:  map[string]chan rpcRequest{},
		stdout:   bufio.NewWriter(os.Stdout),
	}
	agent.parseFlags(os.Args[1:])
	if agent.scriptPath == "" {
		agent.scriptPath = os.Getenv(agentscript.EnvScript)
	}
	if agent.logPath == "" {
		agent.logPath = os.Getenv(agentscript.EnvLog)
	}

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, stdinInitialBytes), stdinMaxBytes)
	for scanner.Scan() {
		var request rpcRequest
		if json.Unmarshal(scanner.Bytes(), &request) != nil {
			continue
		}
		if request.Method == "" && len(request.ID) > 0 {
			agent.deliverResponse(request)
			continue
		}
		if request.Method == "" {
			continue
		}
		agent.dispatch(request)
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent: read stdin:", err)
		os.Exit(1)
	}
}

func (agent *fakeAgent) parseFlags(arguments []string) {
	for index := 0; index < len(arguments); index++ {
		hasValue := index+1 < len(arguments)
		switch {
		case arguments[index] == "--script" && hasValue:
			agent.scriptPath = arguments[index+1]
			index++
		case arguments[index] == "--log" && hasValue:
			agent.logPath = arguments[index+1]
			index++
		case arguments[index] == "--hold-script-ms" && hasValue:
			if milliseconds, err := strconv.Atoi(arguments[index+1]); err == nil {
				agent.holdScript = time.Duration(milliseconds) * time.Millisecond
			}
			index++
		}
	}
}

// readScript loads the script; with holdScript set the file stays open that long, as a slow reader would keep it.
func (agent *fakeAgent) readScript() (agentscript.Script, error) {
	if agent.holdScript <= 0 {
		return agentscript.ReadScript(agent.scriptPath)
	}
	file, err := os.Open(agent.scriptPath)
	if err != nil {
		return agentscript.ReadScript(agent.scriptPath)
	}
	defer file.Close()
	time.Sleep(agent.holdScript)
	var script agentscript.Script
	err = json.NewDecoder(file).Decode(&script)
	return script, err
}

func (agent *fakeAgent) dispatch(request rpcRequest) {
	isRequest := len(request.ID) > 0
	switch request.Method {
	case "initialize":
		agent.initialize(request)
	case "session/new":
		var params struct {
			Cwd        string      `json:"cwd"`
			MCPServers []mcpServer `json:"mcpServers"`
		}
		_ = json.Unmarshal(request.Params, &params)
		script, _ := agent.readScript()
		time.Sleep(time.Duration(script.SessionNewDelayMs) * time.Millisecond)
		session := agent.openSession("", params.Cwd, params.MCPServers)
		agent.reply(request.ID, map[string]any{"sessionId": session.id})
	case "session/resume", "session/load":
		var params struct {
			SessionID  string      `json:"sessionId"`
			Cwd        string      `json:"cwd"`
			MCPServers []mcpServer `json:"mcpServers"`
		}
		_ = json.Unmarshal(request.Params, &params)
		agent.appendLog(agentscript.LogEntry{Kind: agentscript.KindResume, Session: params.SessionID, Cwd: params.Cwd})
		script, _ := agent.readScript()
		if script.ResumeFail != "" {
			agent.fail(request.ID, script.ResumeFail)
			return
		}
		agent.openSession(params.SessionID, params.Cwd, params.MCPServers)
		agent.reply(request.ID, map[string]any{})
	case "session/set_mode":
		agent.reply(request.ID, map[string]any{})
	case "session/set_config_option":
		var params struct {
			SessionID string `json:"sessionId"`
			ConfigID  string `json:"configId"`
			Value     string `json:"value"`
		}
		_ = json.Unmarshal(request.Params, &params)
		agent.appendLog(agentscript.LogEntry{
			Kind: agentscript.KindConfig, Session: params.SessionID,
			Tool: params.ConfigID, Text: params.Value,
		})
		agent.reply(request.ID, map[string]any{"configOptions": []any{}})
	case "session/prompt":
		go agent.handlePrompt(request)
	case "session/cancel":
		var params struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(request.Params, &params)
		agent.appendLog(agentscript.LogEntry{Kind: agentscript.KindCancel, Session: params.SessionID})
	default:
		if isRequest {
			agent.send(map[string]any{
				"jsonrpc": "2.0", "id": request.ID,
				"error": map[string]any{"code": errorCodeMethodNotFound, "message": "method not found: " + request.Method},
			})
		}
	}
}

// initialize records the request and answers it as the script says.
func (agent *fakeAgent) initialize(request rpcRequest) {
	script, _ := agent.readScript()
	entry := agentscript.LogEntry{Kind: agentscript.KindInitialize}
	if script.Initialize == agentscript.InitializeSilent {
		// the listener lives as long as the process, so a test can tell whether the process has ended
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			agent.fail(request.ID, "listen: "+err.Error())
			return
		}
		entry.Text = listener.Addr().String()
		agent.appendLog(entry)
		return
	}
	agent.appendLog(entry)
	if script.Initialize == agentscript.InitializeError {
		agent.fail(request.ID, "not authenticated")
		return
	}
	agent.reply(request.ID, map[string]any{
		"protocolVersion":   1,
		"agentCapabilities": map[string]any{"loadSession": false},
		"authMethods":       []any{},
	})
}

// openSession 登記一個 session；sessionID 為空時配發新 id。
func (agent *fakeAgent) openSession(sessionID, cwd string, servers []mcpServer) *agentSession {
	agent.sessionsMutex.Lock()
	defer agent.sessionsMutex.Unlock()
	if sessionID == "" {
		agent.sessionCount++
		sessionID = fmt.Sprintf("fake-%d-%d", os.Getpid(), agent.sessionCount)
	}
	session := &agentSession{id: sessionID, cwd: cwd, servers: servers}
	agent.sessions[sessionID] = session
	agent.appendLog(agentscript.LogEntry{Kind: agentscript.KindSession, Session: sessionID, Cwd: cwd})
	return session
}

// handlePrompt 處理一個 session/prompt：記錄、選規則、依序執行動作、回報結束。
func (agent *fakeAgent) handlePrompt(request rpcRequest) {
	var params struct {
		SessionID string `json:"sessionId"`
		Prompt    []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(request.Params, &params)
	var texts []string
	for _, block := range params.Prompt {
		if block.Type == "text" {
			texts = append(texts, block.Text)
		}
	}
	promptText := strings.Join(texts, "\n")
	agent.appendLog(agentscript.LogEntry{Kind: agentscript.KindPrompt, Session: params.SessionID, Text: promptText})

	agent.sessionsMutex.Lock()
	session := agent.sessions[params.SessionID]
	agent.sessionsMutex.Unlock()

	script, err := agent.readScript()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent:", err)
	}

	if rule := script.SelectRule(promptText); rule != nil {
		allowed := true
		for _, action := range rule.Actions {
			if action.DelayMs > 0 {
				time.Sleep(time.Duration(action.DelayMs) * time.Millisecond)
			}
			if action.Fail != "" {
				agent.fail(request.ID, action.Fail)
				return
			}
			if action.Reply != "" {
				agent.streamText(params.SessionID, action.Reply)
			}
			if action.Ask != nil && session != nil {
				allowed = agent.requestPermission(session.id, action.Ask)
			}
			if action.Call != nil && session != nil && (allowed || !action.Call.RequireAllowed) {
				agent.callTool(session, promptText, action.Call)
			}
		}
	}

	agent.reply(request.ID, map[string]any{"stopReason": "end_turn"})
}

func (agent *fakeAgent) streamText(sessionID, text string) {
	agent.send(map[string]any{
		"jsonrpc": "2.0", "method": "session/update",
		"params": map[string]any{
			"sessionId": sessionID,
			"update": map[string]any{
				"sessionUpdate": "agent_message_chunk",
				"content":       map[string]any{"type": "text", "text": text},
			},
		},
	})
}

// requestPermission 向 client 送 session/request_permission，記錄允許／拒絕並回傳是否允許。
func (agent *fakeAgent) requestPermission(sessionID string, ask *agentscript.PermissionAsk) bool {
	requestID := fmt.Sprintf("perm-%d", agent.nextID.Add(1))
	responseCh := make(chan rpcRequest, 1)
	agent.pendingMutex.Lock()
	agent.pending[requestID] = responseCh
	agent.pendingMutex.Unlock()
	defer func() {
		agent.pendingMutex.Lock()
		delete(agent.pending, requestID)
		agent.pendingMutex.Unlock()
	}()

	toolCall := map[string]any{
		"toolCallId": fmt.Sprintf("tc-%s", requestID),
		"title":      ask.Title,
		"kind":       ask.Kind,
	}
	if ask.Path != "" {
		toolCall["rawInput"] = map[string]any{"file_path": ask.Path}
		toolCall["locations"] = []any{map[string]any{"path": ask.Path}}
	}
	agent.send(map[string]any{
		"jsonrpc": "2.0",
		"id":      requestID,
		"method":  "session/request_permission",
		"params": map[string]any{
			"sessionId": sessionID,
			"toolCall":  toolCall,
			"options": []any{
				map[string]any{"optionId": "allow-once", "name": "Allow", "kind": "allow_once"},
				map[string]any{"optionId": "reject-once", "name": "Reject", "kind": "reject_once"},
			},
		},
	})

	entry := agentscript.LogEntry{
		Kind: agentscript.KindPermission, Session: sessionID,
		AskKind: ask.Kind, Title: ask.Title,
	}
	select {
	case response := <-responseCh:
		entry.IsError = !permissionAllowed(response.Result)
	case <-time.After(permissionTimeout):
		entry.IsError = true
		entry.Text = "permission timed out"
	}
	agent.appendLog(entry)
	return !entry.IsError
}

func permissionAllowed(result json.RawMessage) bool {
	var decoded struct {
		Outcome struct {
			Outcome  string `json:"outcome"`
			OptionID string `json:"optionId"`
		} `json:"outcome"`
	}
	if json.Unmarshal(result, &decoded) != nil {
		return false
	}
	if decoded.Outcome.Outcome != "selected" {
		return false
	}
	id := strings.ToLower(decoded.Outcome.OptionID)
	return strings.Contains(id, "allow")
}

func (agent *fakeAgent) deliverResponse(response rpcRequest) {
	id := strings.Trim(string(response.ID), `"`)
	agent.pendingMutex.Lock()
	ch := agent.pending[id]
	agent.pendingMutex.Unlock()
	if ch == nil {
		return
	}
	select {
	case ch <- response:
	default:
	}
}

// callTool 透過 session 的第一個 MCP server 呼叫工具，並把結果寫入紀錄。
func (agent *fakeAgent) callTool(session *agentSession, promptText string, call *agentscript.Call) {
	ctx, cancel := context.WithTimeout(context.Background(), toolCallTimeout)
	defer cancel()

	entry := agentscript.LogEntry{Kind: agentscript.KindToolResult, Session: session.id, Tool: call.Tool}
	defer func() { agent.appendLog(entry) }()

	if session.mcpClient == nil {
		if len(session.servers) == 0 {
			entry.IsError, entry.Text = true, "session has no MCP server"
			return
		}
		server := session.servers[0]
		headers := map[string]string{}
		for _, header := range server.Headers {
			headers[header.Name] = header.Value
		}
		client := &mcpclient.Client{URL: server.URL, Headers: headers}
		if err := client.Initialize(ctx); err != nil {
			entry.IsError, entry.Text = true, err.Error()
			return
		}
		session.mcpClient = client
	}

	arguments, isMap := expandPlaceholders(call.Args, extractChatID(promptText)).(map[string]any)
	if !isMap {
		arguments = map[string]any{}
	}
	result, err := session.mcpClient.CallTool(ctx, call.Tool, arguments)
	if err != nil {
		entry.IsError, entry.Text = true, err.Error()
		return
	}
	entry.IsError, entry.Text = result.IsError, result.Text
}

func extractChatID(promptText string) string {
	if match := chatTagPattern.FindStringSubmatch(promptText); match != nil {
		return match[1]
	}
	return ""
}

// expandPlaceholders 遞迴把字串中的 {{chat_id}} 換成 chatID。
func expandPlaceholders(value any, chatID string) any {
	switch typed := value.(type) {
	case string:
		return strings.ReplaceAll(typed, "{{chat_id}}", chatID)
	case map[string]any:
		expanded := make(map[string]any, len(typed))
		for key, element := range typed {
			expanded[key] = expandPlaceholders(element, chatID)
		}
		return expanded
	case []any:
		expanded := make([]any, len(typed))
		for index, element := range typed {
			expanded[index] = expandPlaceholders(element, chatID)
		}
		return expanded
	default:
		return value
	}
}

func (agent *fakeAgent) appendLog(entry agentscript.LogEntry) {
	if agent.logPath == "" {
		return
	}
	if err := agentscript.AppendLog(agent.logPath, entry); err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent:", err)
	}
}

// fail 以 JSON-RPC 錯誤結束一個請求。
func (agent *fakeAgent) fail(id json.RawMessage, message string) {
	agent.send(map[string]any{
		"jsonrpc": "2.0", "id": id,
		"error": map[string]any{"code": errorCodeInternal, "message": message},
	})
}

func (agent *fakeAgent) reply(id json.RawMessage, result any) {
	agent.send(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (agent *fakeAgent) send(message map[string]any) {
	encoded, err := json.Marshal(message)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent: marshal message:", err)
		return
	}
	agent.stdoutMutex.Lock()
	defer agent.stdoutMutex.Unlock()
	if _, err := agent.stdout.Write(append(encoded, '\n')); err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent: write stdout:", err)
		return
	}
	if err := agent.stdout.Flush(); err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent: flush stdout:", err)
	}
}
