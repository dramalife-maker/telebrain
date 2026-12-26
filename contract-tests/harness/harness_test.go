package harness

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/contract-tests/internal/agentscript"
	"telebrain/contract-tests/internal/mcpclient"
)

const unitTestTimeout = 30 * time.Second

func TestMain(m *testing.M) {
	code := m.Run()
	Cleanup()
	os.Exit(code)
}

// Feature: 受測執行檔路徑
//
//	Scenario: 解析 TELEBRAIN_BIN（contract-tests: Contract test suite execution）
//	  Given 不同的環境變數值
//	  When 呼叫 ResolveBinPath
//	  Then 錯誤訊息都點名 TELEBRAIN_BIN；存在的檔案則回傳路徑
func Test_ResolveBinPath_NamesVariable_Table(t *testing.T) {
	existingFile := filepath.Join(t.TempDir(), "telebrain")
	if err := os.WriteFile(existingFile, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		value     string
		wantError bool
	}{
		{name: "unset", value: "", wantError: true},
		{name: "missing file", value: filepath.Join(t.TempDir(), "absent.exe"), wantError: true},
		{name: "directory", value: t.TempDir(), wantError: true},
		{name: "existing file", value: existingFile, wantError: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ResolveBinPath(func(string) string { return testCase.value })
			if !testCase.wantError {
				if err != nil || got != testCase.value {
					t.Fatalf("ResolveBinPath = %q, %v", got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "TELEBRAIN_BIN") {
				t.Fatalf("error %v does not name TELEBRAIN_BIN", err)
			}
		})
	}
}

// Feature: 假 Bot API 替換點檢查
//
//	Scenario: 執行檔必須含替換點名稱（contract-tests: Fake external services）
//	  Given 含或不含 TELEBRAIN_TELEGRAM_API_URL 字串的檔案
//	  When 呼叫 CheckTelegramOverride
//	  Then 缺少時回傳 ErrNoTelegramOverride
func Test_CheckTelegramOverride_RequiresVariableName_Table(t *testing.T) {
	directory := t.TempDir()
	tests := []struct {
		name    string
		content string
		wantErr error
	}{
		{name: "without the name", content: "nothing here", wantErr: ErrNoTelegramOverride},
		{name: "with the name", content: "xx " + EnvTelegramAPI + " yy", wantErr: nil},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			path := filepath.Join(directory, strings.ReplaceAll(testCase.name, " ", "-"))
			if err := os.WriteFile(path, []byte(testCase.content), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := CheckTelegramOverride(path); err != testCase.wantErr {
				t.Fatalf("CheckTelegramOverride = %v, want %v", err, testCase.wantErr)
			}
		})
	}
}

// mcpStub is a minimal MCP server that records tools/call requests.
type mcpStub struct {
	server *httptest.Server

	mutex         sync.Mutex
	toolCalls     []map[string]any
	authorization []string
}

func newMCPStub(t *testing.T, isSSEReply bool) *mcpStub {
	t.Helper()
	stub := &mcpStub{}
	stub.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		var message struct {
			ID     *int64         `json:"id"`
			Method string         `json:"method"`
			Params map[string]any `json:"params"`
		}
		_ = json.Unmarshal(body, &message)
		stub.mutex.Lock()
		stub.authorization = append(stub.authorization, request.Header.Get("Authorization"))
		stub.mutex.Unlock()
		if message.ID == nil {
			writer.WriteHeader(http.StatusAccepted)
			return
		}
		var result any
		switch message.Method {
		case "initialize":
			writer.Header().Set("Mcp-Session-Id", "stub-session")
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "stub", "version": "0"}}
		case "tools/call":
			stub.mutex.Lock()
			stub.toolCalls = append(stub.toolCalls, message.Params)
			stub.mutex.Unlock()
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "queued"}}}
		default:
			result = map[string]any{}
		}
		encoded, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": *message.ID, "result": result})
		if isSSEReply {
			writer.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(writer, "event: message\ndata: %s\n\n", encoded)
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(encoded)
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (stub *mcpStub) listToolCalls() []map[string]any {
	stub.mutex.Lock()
	defer stub.mutex.Unlock()
	return append([]map[string]any(nil), stub.toolCalls...)
}

// acpPeer drives a fakeagent process the way telebrain's ACP client does.
type acpPeer struct {
	stdin           io.WriteCloser
	stdout          *bufio.Scanner
	notifications   []map[string]any
	lastRequestID   int
	allowPermission bool // default false; unit tests set true when the script asks
}

func startAgentProcess(t *testing.T, agent *FakeAgent) *acpPeer {
	t.Helper()
	command := exec.Command(agent.Command, append(agent.Args(), "--allowedTools", "mcp__*")...)
	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatalf("start fakeagent: %v", err)
	}
	peer := &acpPeer{stdin: stdin, stdout: bufio.NewScanner(stdout)}
	peer.stdout.Buffer(make([]byte, 0, 1<<16), 1<<22)
	t.Cleanup(func() { _ = stdin.Close(); _ = command.Wait() })
	return peer
}

// sendRequest 送出一個請求，回傳對應 id 的 result；途中收到的通知存入 notifications。
func (peer *acpPeer) sendRequest(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	message := peer.waitResponse(t, method, params)
	if message["error"] != nil {
		t.Fatalf("%s: %v", method, message["error"])
	}
	result, _ := message["result"].(map[string]any)
	return result
}

// sendNotification 送出無 id 的 JSON-RPC 通知。
func (peer *acpPeer) sendNotification(t *testing.T, method string, params any) {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.stdin.Write(append(encoded, '\n')); err != nil {
		t.Fatalf("write %s: %v", method, err)
	}
}

// sendRequestExpectError 送出請求並回傳 JSON-RPC error.message。
func (peer *acpPeer) sendRequestExpectError(t *testing.T, method string, params any) string {
	t.Helper()
	message := peer.waitResponse(t, method, params)
	errorObject, _ := message["error"].(map[string]any)
	text, _ := errorObject["message"].(string)
	if text == "" {
		t.Fatalf("%s: want error, got %v", method, message)
	}
	return text
}

func (peer *acpPeer) waitResponse(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	peer.lastRequestID++
	requestID := peer.lastRequestID
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": requestID, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.stdin.Write(append(encoded, '\n')); err != nil {
		t.Fatalf("write %s: %v", method, err)
	}
	deadline := time.Now().Add(unitTestTimeout)
	for time.Now().Before(deadline) {
		if !peer.stdout.Scan() {
			break
		}
		var message map[string]any
		if json.Unmarshal(peer.stdout.Bytes(), &message) != nil {
			continue
		}
		if responseID, isNumber := message["id"].(float64); isNumber && int(responseID) == requestID {
			return message
		}
		if inboundMethod, hasMethod := message["method"].(string); hasMethod {
			if message["id"] != nil && inboundMethod == "session/request_permission" {
				peer.replyPermission(t, message, peer.allowPermission)
				continue
			}
			peer.notifications = append(peer.notifications, message)
			continue
		}
	}
	t.Fatalf("%s: agent output ended", method)
	return nil
}

// replyPermission answers an inbound session/request_permission from the fake agent.
func (peer *acpPeer) replyPermission(t *testing.T, request map[string]any, allow bool) {
	t.Helper()
	optionID := "reject-once"
	if allow {
		optionID = "allow-once"
	}
	encoded, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": request["id"],
		"result": map[string]any{
			"outcome": map[string]any{"outcome": "selected", "optionId": optionID},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.stdin.Write(append(encoded, '\n')); err != nil {
		t.Fatalf("reply permission: %v", err)
	}
}

// Feature: 假 agent
//
//	Scenario: 依腳本回覆並呼叫 MCP 工具（contract-tests: Fake external services）
//	  Given 腳本規則「ping → 回覆文字並呼叫 send_message」與一個 MCP 替身
//	  When 以 ACP 完成 initialize、session/new、session/prompt
//	  Then 工具被以展開後的 chat_id 與帶 token 的標頭呼叫，prompt 與工具結果被記錄
func Test_FakeAgent_FollowsScript_CallsMCPTool(t *testing.T) {
	tests := []struct {
		name       string
		isSSEReply bool
	}{
		{name: "json replies", isSSEReply: false},
		{name: "sse replies", isSSEReply: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stub := newMCPStub(t, testCase.isSSEReply)
			agent := NewFakeAgent(t, t.TempDir())
			agent.SetScript(t, Script{Rules: []Rule{{
				Match: "ping",
				Actions: []Action{
					{Reply: "thinking"},
					{Call: &Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "pong"}}},
				},
			}}})
			peer := startAgentProcess(t, agent)

			initialized := peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
			if initialized["protocolVersion"] != float64(1) {
				t.Fatalf("initialize result: %v", initialized)
			}
			created := peer.sendRequest(t, "session/new", map[string]any{
				"cwd": t.TempDir(),
				"mcpServers": []any{map[string]any{
					"type": "http", "name": "telebrain", "url": stub.server.URL + "/mcp",
					"headers": []any{map[string]any{"name": "Authorization", "value": "Bearer tok"}},
				}},
			})
			sessionID, _ := created["sessionId"].(string)
			if sessionID == "" {
				t.Fatalf("session/new result: %v", created)
			}
			peer.sendRequest(t, "session/set_mode", map[string]any{"sessionId": sessionID, "modeId": "acceptEdits"})
			finished := peer.sendRequest(t, "session/prompt", map[string]any{
				"sessionId": sessionID,
				"prompt":    []any{map[string]any{"type": "text", "text": "[chat_id=77 thread=none]\nping"}},
			})
			if finished["stopReason"] != "end_turn" {
				t.Fatalf("prompt result: %v", finished)
			}

			toolCalls := stub.listToolCalls()
			if len(toolCalls) != 1 || toolCalls[0]["name"] != "send_message" {
				t.Fatalf("mcp calls: %v", toolCalls)
			}
			arguments, _ := toolCalls[0]["arguments"].(map[string]any)
			if arguments["chat_id"] != "77" || arguments["text"] != "pong" {
				t.Fatalf("tool arguments: %v", arguments)
			}
			if stub.authorization[0] != "Bearer tok" {
				t.Fatalf("authorization header %q", stub.authorization[0])
			}
			if len(peer.notifications) != 1 {
				t.Fatalf("session/update notifications: %v", peer.notifications)
			}
			if prompts := agent.ListPrompts(); len(prompts) != 1 || !strings.Contains(prompts[0], "ping") {
				t.Fatalf("recorded prompts: %v", prompts)
			}
			results := agent.ListToolResults("send_message")
			if len(results) != 1 || results[0].Text != "queued" || results[0].IsError {
				t.Fatalf("recorded tool results: %v", results)
			}
		})
	}
}

// Feature: 假 agent session/resume
//
//	Scenario: 接受 resume 並記錄 session id（contract-tests batch3）
//	  Given 空白腳本
//	  When session/new 再開 session/resume 同一個 id
//	  Then resume 成功且 ListResumes 含該 id
func Test_FakeAgent_Resume_RecordsSessionID(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	sessionID, _ := created["sessionId"].(string)
	peer.sendRequest(t, "session/resume", map[string]any{"sessionId": sessionID, "cwd": t.TempDir(), "mcpServers": []any{}})
	if resumes := agent.ListResumes(); len(resumes) != 1 || resumes[0] != sessionID {
		t.Fatalf("ListResumes = %v, want [%s]", resumes, sessionID)
	}
}

// Feature: 假 agent session/resume
//
//	Scenario: 腳本拒絕 resume（contract-tests batch3）
//	  Given ResumeFail 設為 gone
//	  When session/resume
//	  Then JSON-RPC 錯誤訊息含 gone，且仍記錄 resume 請求
func Test_FakeAgent_Resume_RejectsWhenScriptSaysSo(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{ResumeFail: "gone"})
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	errorMessage := peer.sendRequestExpectError(t, "session/resume", map[string]any{
		"sessionId": "stored-1", "cwd": t.TempDir(), "mcpServers": []any{},
	})
	if !strings.Contains(errorMessage, "gone") {
		t.Fatalf("resume error = %q", errorMessage)
	}
	if resumes := agent.ListResumes(); len(resumes) != 1 || resumes[0] != "stored-1" {
		t.Fatalf("ListResumes = %v", resumes)
	}
}

// Feature: 假 agent 紀錄
//
//	Scenario: ClearLog 清空後 ListResumes 為空（contract-tests batch3）
func Test_FakeAgent_ClearLog_DropsPriorEntries(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	peer.sendRequest(t, "session/resume", map[string]any{"sessionId": "x", "cwd": t.TempDir(), "mcpServers": []any{}})
	if len(agent.ListResumes()) != 1 {
		t.Fatalf("precondition resumes: %v", agent.ListResumes())
	}
	agent.ClearLog(t)
	if len(agent.ListResumes()) != 0 || len(agent.ListPrompts()) != 0 {
		t.Fatalf("after ClearLog resumes=%v prompts=%v", agent.ListResumes(), agent.ListPrompts())
	}
}

// Feature: harness 多 agent 設定
//
//	Scenario: AgentNames 寫入多個 enabled agent，第一個是 brain.agent（contract-tests batch3）
func Test_FillConfig_WritesMultipleAgents(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	instance := &Instance{Port: 9, MCPToken: "tok", Agent: agent}
	config := map[string]any{"brain": map[string]any{}}
	instance.fillConfig(config, Options{
		ChatID: 1, UserID: 1, Agent: agent, AgentNames: []string{"a1", "a2"}, ExtraChatIDs: []int64{2},
	})
	if brain := config["brain"].(map[string]any); brain["agent"] != "a1" {
		t.Fatalf("brain.agent = %v", brain["agent"])
	}
	agents := config["agents"].(map[string]any)
	if agents["a1"] == nil || agents["a2"] == nil || agents["fake"] != nil {
		t.Fatalf("agents = %v", agents)
	}
	allowed := config["chat"].(map[string]any)["allowed"].(map[string]any)
	if allowed["1"] == nil || allowed["2"] == nil {
		t.Fatalf("allowed = %v", allowed)
	}
}

// Feature: 假 agent
//
//	Scenario: 沒有符合的規則（contract-tests: Fake external services）
//	  Given 只有 Match 為 other 的規則
//	  When 收到 hello
//	  Then 不串流文字、回合以 end_turn 結束，prompt 仍被記錄
func Test_FakeAgent_EndsTurn_NoMatchingRule(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{Rules: []Rule{{Match: "other"}}})
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})

	finished := peer.sendRequest(t, "session/prompt", map[string]any{
		"sessionId": created["sessionId"],
		"prompt":    []any{map[string]any{"type": "text", "text": "hello"}},
	})

	if finished["stopReason"] != "end_turn" || len(peer.notifications) != 0 {
		t.Fatalf("result %v notifications %v", finished, peer.notifications)
	}
	if len(agent.ListPrompts()) != 1 {
		t.Fatalf("prompts: %v", agent.ListPrompts())
	}
}

// callBotAPI is askBotAPI for a call that must succeed.
func callBotAPI(ctx context.Context, t *testing.T, bot *FakeBot, method string, body map[string]any) map[string]any {
	t.Helper()
	decoded := askBotAPI(ctx, t, bot, method, body)
	if decoded["ok"] != true {
		t.Fatalf("%s: %v", method, decoded)
	}
	return decoded
}

func askBotAPI(ctx context.Context, t *testing.T, bot *FakeBot, method string, body map[string]any) map[string]any {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, bot.URL()+"/bot123:ABC/"+method, strings.NewReader(string(encoded)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	defer response.Body.Close()
	var decoded map[string]any
	if err := json.NewDecoder(response.Body).Decode(&decoded); err != nil {
		t.Fatalf("%s: decode: %v", method, err)
	}
	return decoded
}

// Feature: 假 Bot API
//
//	Scenario: 記錄請求並提供注入的更新（contract-tests: Fake external services）
//	  Given 新的假 Bot
//	  When 呼叫 getMe、注入訊息後 getUpdates、確認 offset、再 sendMessage
//	  Then getMe 回 bot 身分；更新送出一次；送出的訊息被記錄且只算到目標 chat
func Test_FakeBot_ServesUpdatesAndRecords_InjectedMessage(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)

	me, _ := callBotAPI(ctx, t, bot, "getMe", nil)["result"].(map[string]any)
	if me["is_bot"] != true || me["username"] != BotUsername {
		t.Fatalf("getMe: %v", me)
	}

	bot.SendText(1001, 1001, "ping")
	updates, _ := callBotAPI(ctx, t, bot, "getUpdates", map[string]any{"offset": 0, "timeout": 0})["result"].([]any)
	if len(updates) != 1 {
		t.Fatalf("updates: %v", updates)
	}
	update, _ := updates[0].(map[string]any)
	message, _ := update["message"].(map[string]any)
	sender, _ := message["from"].(map[string]any)
	if message["text"] != "ping" || sender["id"] != float64(1001) {
		t.Fatalf("update: %v", update)
	}

	nextOffset, _ := update["update_id"].(float64)
	remaining, _ := callBotAPI(ctx, t, bot, "getUpdates", map[string]any{"offset": int64(nextOffset) + 1, "timeout": 0})["result"].([]any)
	if len(remaining) != 0 {
		t.Fatalf("confirmed update was served again: %v", remaining)
	}

	sent, _ := callBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": 1001, "text": "pong"})["result"].(map[string]any)
	if sent["text"] != "pong" || sent["message_id"] == nil {
		t.Fatalf("sendMessage result: %v", sent)
	}
	if delivered := bot.ListDelivered(1001); len(delivered) != 1 || delivered[0].Text() != "pong" {
		t.Fatalf("delivered to 1001: %v", delivered)
	}
	if delivered := bot.ListDelivered(2002); len(delivered) != 0 {
		t.Fatalf("delivered to 2002: %v", delivered)
	}
}

// Feature: 假 Bot API
//
//	Scenario: 長輪詢在更新到達時立即回應
//	  Given 一個進行中的 getUpdates（timeout 2 秒）
//	  When 200ms 後注入一則訊息
//	  Then 輪詢在逾時前回傳該更新
func Test_FakeBot_LongPoll_ReturnsWhenUpdateArrives(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	time.AfterFunc(200*time.Millisecond, func() { bot.SendText(1001, 1001, "late") })

	startedAt := time.Now()
	updates, _ := callBotAPI(ctx, t, bot, "getUpdates", map[string]any{"offset": 0, "timeout": 2})["result"].([]any)

	if len(updates) != 1 || time.Since(startedAt) > 1500*time.Millisecond {
		t.Fatalf("got %v after %s", updates, time.Since(startedAt))
	}
}

// Feature: 假 Bot API
//
//	Scenario: 注入按鈕 callback
//	  Given 新的假 Bot
//	  When 呼叫 PressButton
//	  Then getUpdates 回傳帶 data 與原訊息 id 的 callback_query
func Test_FakeBot_PressButton_ServesCallbackQuery(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	bot.PressButton(1001, 1001, 55, "advice:add:3")

	updates, _ := callBotAPI(ctx, t, bot, "getUpdates", map[string]any{"timeout": 0})["result"].([]any)

	update, _ := updates[0].(map[string]any)
	callback, _ := update["callback_query"].(map[string]any)
	callbackMessage, _ := callback["message"].(map[string]any)
	if callback["data"] != "advice:add:3" || callbackMessage["message_id"] != float64(55) {
		t.Fatalf("callback: %v", callback)
	}
}

// Feature: 假 Bot API
//
//	Scenario: 已送達文字包含新訊息與編輯（contract-tests: Fake external services）
//	  Given 對 1001 先 sendMessage 再 editMessageText，另對 2002 編輯一則
//	  When 查詢 ListDelivered(1001) 與 ListRequestsTo(2002)
//	  Then 1001 有兩筆且第二筆是編輯後的 pong；2002 有一筆請求
func Test_FakeBot_ListDelivered_CoversSendAndEdit(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	callBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": 1001, "text": "…"})
	callBotAPI(ctx, t, bot, "editMessageText", map[string]any{"chat_id": 1001, "message_id": 1000, "text": "pong"})
	callBotAPI(ctx, t, bot, "editMessageText", map[string]any{"chat_id": 2002, "message_id": 1, "text": "other"})

	delivered := bot.ListDelivered(1001)

	if len(delivered) != 2 || delivered[1].Method != "editMessageText" || delivered[1].Text() != "pong" {
		t.Fatalf("delivered: %v", delivered)
	}
	if requests := bot.ListRequestsTo(2002); len(requests) != 1 {
		t.Fatalf("requests to 2002: %v", requests)
	}
}

// sendRequestExpectingError 送出請求並回傳 error 物件；收到 result 時視為失敗。
func (peer *acpPeer) sendRequestExpectingError(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	peer.lastRequestID++
	requestID := peer.lastRequestID
	encoded, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": requestID, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.stdin.Write(append(encoded, '\n')); err != nil {
		t.Fatalf("write %s: %v", method, err)
	}
	for peer.stdout.Scan() {
		var message map[string]any
		if json.Unmarshal(peer.stdout.Bytes(), &message) != nil {
			continue
		}
		if responseID, isResponse := message["id"].(float64); isResponse && int(responseID) == requestID {
			failure, _ := message["error"].(map[string]any)
			if failure == nil {
				t.Fatalf("%s: expected an error, got %v", method, message)
			}
			return failure
		}
	}
	t.Fatalf("%s: agent output ended", method)
	return nil
}

// Feature: 假 agent
//
//	Scenario: 腳本讓回合失敗（contract-tests: Second scenario batch for commands, memory and session summaries）
//	  Given 規則「summary → fail」與一般規則
//	  When 先送符合 fail 的 prompt，再送一般 prompt
//	  Then 第一個回合以 JSON-RPC 錯誤結束且不串流文字；第二個回合正常結束
func Test_FakeAgent_FailAction_ErrorsTheTurn(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{Rules: []Rule{
		{Match: "summary", Actions: []Action{{Fail: "boom"}}},
		{Match: "", Actions: []Action{{Reply: "ok"}}},
	}})
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})

	failure := peer.sendRequestExpectingError(t, "session/prompt", map[string]any{
		"sessionId": created["sessionId"], "prompt": []any{map[string]any{"type": "text", "text": "summary please"}},
	})
	notificationsAfterFailure := len(peer.notifications)
	finished := peer.sendRequest(t, "session/prompt", map[string]any{
		"sessionId": created["sessionId"], "prompt": []any{map[string]any{"type": "text", "text": "hello"}},
	})

	if failure["message"] != "boom" || notificationsAfterFailure != 0 || finished["stopReason"] != "end_turn" {
		t.Fatalf("failure %v, notifications %d, finished %v", failure, notificationsAfterFailure, finished)
	}
}

// Feature: 假 agent 紀錄
//
//	Scenario: 依 session 分組的 prompt（contract-tests: Second scenario batch for commands, memory and session summaries）
//	  Given 同一個假 agent 行程開了兩個有 prompt 的 session，與一個沒收到 prompt 的 session
//	  When 呼叫 ListSessions 與 ListPromptedSessions
//	  Then 依開啟順序回傳全部 session，各自帶有依序的 prompt；後者略過沒收到 prompt 的 session
func Test_FakeAgent_ListSessions_GroupsPromptsBySession(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	first := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	second := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	for _, step := range []struct {
		session any
		text    string
	}{{first["sessionId"], "a1"}, {second["sessionId"], "b1"}, {first["sessionId"], "a2"}} {
		peer.sendRequest(t, "session/prompt", map[string]any{"sessionId": step.session, "prompt": []any{map[string]any{"type": "text", "text": step.text}}})
	}

	peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	sessions := agent.ListSessions()
	prompted := agent.ListPromptedSessions()

	if len(sessions) != 3 || len(prompted) != 2 || prompted[1].ID != second["sessionId"] {
		t.Fatalf("sessions: %+v prompted: %+v", sessions, prompted)
	}
	if sessions[0].ID != first["sessionId"] || strings.Join(sessions[0].Prompts, ",") != "a1,a2" ||
		sessions[1].ID != second["sessionId"] || strings.Join(sessions[1].Prompts, ",") != "b1" {
		t.Fatalf("sessions: %+v", sessions)
	}
}

// Feature: 假 Bot API
//
//	Scenario: 在話題內送出訊息（contract-tests: Second scenario batch for commands, memory and session summaries）
//	  Given 新的假 Bot
//	  When 呼叫 SendTextInThread 指定話題 42
//	  Then getUpdates 回傳帶 message_thread_id 42 的文字訊息
func Test_FakeBot_SendTextInThread_ServesThreadId(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	bot.SendTextInThread(1001, 1001, 42, "hi")

	updates, _ := callBotAPI(ctx, t, bot, "getUpdates", map[string]any{"timeout": 0})["result"].([]any)

	update, _ := updates[0].(map[string]any)
	message, _ := update["message"].(map[string]any)
	if message["message_thread_id"] != float64(42) || message["text"] != "hi" {
		t.Fatalf("message: %v", message)
	}
}

// Feature: 假 Bot API forum topic
//
//	Scenario: 建立與關閉 forum topic 並記錄請求（contract-tests batch4）
func Test_FakeBot_ForumTopic_CreateAndClose(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)

	created := callBotAPI(ctx, t, bot, "createForumTopic", map[string]any{
		"chat_id": int64(-1001), "name": "修登入",
	})
	result, _ := created["result"].(map[string]any)
	if result["name"] != "修登入" || result["message_thread_id"] == nil {
		t.Fatalf("createForumTopic result = %v", result)
	}
	topicID := int64(result["message_thread_id"].(float64))

	callBotAPI(ctx, t, bot, "closeForumTopic", map[string]any{
		"chat_id": int64(-1001), "message_thread_id": topicID,
	})
	callBotAPI(ctx, t, bot, "deleteForumTopic", map[string]any{
		"chat_id": int64(1001), "message_thread_id": topicID,
	})

	creates := bot.ListRequestsNamed("createForumTopic")
	if len(creates) != 1 || creates[0].Name() != "修登入" || creates[0].ChatID() != "-1001" {
		t.Fatalf("creates = %+v", creates)
	}
	if closes := bot.ListRequestsNamed("closeForumTopic"); len(closes) != 1 || closes[0].MessageThreadID() != strconv.FormatInt(topicID, 10) {
		t.Fatalf("closes = %+v", bot.ListRequestsNamed("closeForumTopic"))
	}
	if deletes := bot.ListRequestsNamed("deleteForumTopic"); len(deletes) != 1 || deletes[0].ChatID() != "1001" {
		t.Fatalf("deletes = %+v", bot.ListRequestsNamed("deleteForumTopic"))
	}
}

// Feature: 假 Bot API getChat
//
//	Scenario: 負數 chat_id 回 is_forum（contract-tests batch4）
func Test_FakeBot_GetChat_MarksForumForNegativeID(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	forum := callBotAPI(ctx, t, bot, "getChat", map[string]any{"chat_id": int64(-1001)})
	chat, _ := forum["result"].(map[string]any)
	if chat["type"] != "supergroup" || chat["is_forum"] != true {
		t.Fatalf("forum chat = %v", chat)
	}
	private := callBotAPI(ctx, t, bot, "getChat", map[string]any{"chat_id": int64(1001)})
	privateChat, _ := private["result"].(map[string]any)
	if privateChat["type"] != "private" || privateChat["is_forum"] != nil {
		t.Fatalf("private chat = %v", privateChat)
	}
}

// Feature: 假 agent 記錄 cwd 與 cancel
//
//	Scenario: session/new 記錄 cwd；session/cancel 記錄 cancel（contract-tests batch4）
func Test_FakeAgent_RecordsCwdAndCancel(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	cwd := t.TempDir()
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	sessionID, _ := created["sessionId"].(string)
	peer.sendNotification(t, "session/cancel", map[string]any{"sessionId": sessionID})
	Eventually(t, unitTestTimeout, "cancel log entry", func() bool {
		return len(agent.ListCancels()) == 1
	})

	sessions := agent.ListSessions()
	if len(sessions) != 1 || sessions[0].Cwd != cwd {
		t.Fatalf("sessions = %+v, want cwd %q", sessions, cwd)
	}
	if cancels := agent.ListCancels(); len(cancels) != 1 || cancels[0] != sessionID {
		t.Fatalf("cancels = %v", cancels)
	}
}

// Feature: 假 agent /task 擷取腳本
//
//	Scenario: 規則可回覆 project/title JSON（contract-tests batch4）
func Test_FakeAgent_ExtractionReply_JSON(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{Rules: []Rule{{
		Match:   "從使用者的 /task 說明中抽出",
		Actions: []Action{{Reply: `{"project":"alpha","title":"修登入"}`}},
	}}})
	peer := startAgentProcess(t, agent)
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	peer.notifications = nil
	finished := peer.sendRequest(t, "session/prompt", map[string]any{
		"sessionId": created["sessionId"],
		"prompt": []any{map[string]any{
			"type": "text",
			"text": "從使用者的 /task 說明中抽出對應專案與濃縮 topic 標題。\n使用者說明：\n幫 alpha 修登入",
		}},
	})
	if finished["stopReason"] != "end_turn" {
		t.Fatalf("result = %v", finished)
	}
	if len(peer.notifications) != 1 {
		t.Fatalf("notifications = %v", peer.notifications)
	}
	params, _ := peer.notifications[0]["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	content, _ := update["content"].(map[string]any)
	if content["text"] != `{"project":"alpha","title":"修登入"}` {
		t.Fatalf("reply text = %v", content)
	}
}

// Feature: harness 專案設定
//
//	Scenario: ProjectSpec 欄位可組出啟用專案（contract-tests batch4）
func Test_ProjectSpec_Fields(t *testing.T) {
	spec := ProjectSpec{Name: "alpha", Description: "CRM", Aliases: []string{"crm"}, SystemPrompt: "看 CHANGELOG", Writable: true}
	if spec.Name != "alpha" || spec.Path != "" || !spec.Writable || spec.SystemPrompt == "" {
		t.Fatalf("spec = %+v", spec)
	}
}

// Feature: 排程輔助
//
//	Scenario: ScheduleSpec.asMap 與 ParseScheduleIDFromMCP（contract-tests batch5）
func Test_ScheduleHelpers_BuildAndParse(t *testing.T) {
	instance := &Instance{ChatID: 1001}
	spec := instance.DefaultStaticSchedule("喝水", "記得喝水", "0 9 * * *", true)
	body := spec.asMap()
	if body["kind"] != "static" || body["chat_id"] != "1001" || body["prompt"] != "記得喝水" {
		t.Fatalf("asMap = %v", body)
	}
	agent := instance.DefaultAgentSchedule("晨會", "整理晨會", "0 9 * * *", "fake", true)
	agent.AgentModel = "sonnet"
	agentBody := agent.asMap()
	if agentBody["agent_type"] != "fake" || agentBody["agent_model"] != "sonnet" {
		t.Fatalf("agent asMap = %v", agentBody)
	}
	id, ok := ParseScheduleIDFromMCP("已建立排程 S-12。\nS-12 [personal] static 喝水")
	if !ok || id != 12 {
		t.Fatalf("ParseScheduleIDFromMCP = %d %v", id, ok)
	}
	rule := AgentScheduleReplyRule("整理晨會", "1001", "晨會好了")
	if rule.Match != "整理晨會" || rule.Actions[0].Call.Tool != "send_message" {
		t.Fatalf("rule = %+v", rule)
	}
}

// Feature: 排程訊息斷言
//
//	Scenario: WaitExactDelivered／CountExactDelivered（contract-tests batch5）
func Test_FakeBot_ExactDelivered(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	callBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": int64(1001), "text": "記得喝水"})
	callBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": int64(1001), "text": "其他"})
	got := bot.WaitExactDelivered(t, 1001, "記得喝水", unitTestTimeout)
	if got.Text() != "記得喝水" {
		t.Fatalf("got = %q", got.Text())
	}
	if bot.CountExactDelivered(1001, "記得喝水") != 1 {
		t.Fatalf("count = %d", bot.CountExactDelivered(1001, "記得喝水"))
	}
}

// Feature: scheduler 設定輔助
//
//	Scenario: SetSchedulerConfig 只寫入 poll_interval，不寫時區（remove-scheduler-timezone: Time zone is fixed to Taiwan time）
func Test_SetSchedulerConfig_Mutates(t *testing.T) {
	config := map[string]any{}
	SetSchedulerConfig(1)(config)
	scheduler := config["scheduler"].(map[string]any)
	if _, hasTimezone := scheduler["timezone"]; hasTimezone || scheduler["poll_interval_seconds"] != 1 || len(scheduler) != 1 {
		t.Fatalf("scheduler = %v", scheduler)
	}
}

// Feature: 假 agent 權限詢問
//
//	Scenario: 腳本送 session/request_permission 並記錄允許（contract-tests batch6）
//	  Given 規則「ask → edit 權限」且 peer 允許
//	  When session/prompt
//	  Then ListPermissions 含 kind=edit、Allowed=true
func Test_FakeAgent_PermissionAsk_RecordsAllow(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{Rules: []Rule{PermissionAskRule("ask", "edit", "Edit file.go", "done")}})
	peer := startAgentProcess(t, agent)
	peer.allowPermission = true
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	sessionID, _ := created["sessionId"].(string)
	finished := peer.sendRequest(t, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": "ask please"}},
	})
	if finished["stopReason"] != "end_turn" {
		t.Fatalf("prompt result: %v", finished)
	}
	got := agent.WaitPermission(t, "edit", "Edit file.go", unitTestTimeout)
	if !got.Allowed || got.Session != sessionID {
		t.Fatalf("permission = %+v", got)
	}
}

// Feature: 假 agent 權限詢問
//
//	Scenario: peer 拒絕時記錄 IsError（contract-tests batch6）
func Test_FakeAgent_PermissionAsk_RecordsDeny(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	agent.SetScript(t, Script{Rules: []Rule{PermissionAskRule("ask", "execute", "Run ls", "done")}})
	peer := startAgentProcess(t, agent)
	peer.allowPermission = false
	peer.sendRequest(t, "initialize", map[string]any{"protocolVersion": 1})
	created := peer.sendRequest(t, "session/new", map[string]any{"cwd": t.TempDir(), "mcpServers": []any{}})
	sessionID, _ := created["sessionId"].(string)
	peer.sendRequest(t, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": "ask please"}},
	})
	got := agent.WaitPermission(t, "execute", "Run ls", unitTestTimeout)
	if got.Allowed {
		t.Fatalf("expected deny, got %+v", got)
	}
}

// Feature: audit log 觀測
//
//	Scenario: AuditLogContains 讀主檔與 WAL（contract-tests batch6）
func Test_AuditLogContains_ReadsDBFiles(t *testing.T) {
	directory := t.TempDir()
	dbPath := filepath.Join(directory, "telebrain.db")
	if err := os.WriteFile(dbPath, []byte("prefix "+AuditDeniedMarker+" edit secret.txt suffix"), 0o644); err != nil {
		t.Fatal(err)
	}
	instance := &Instance{DBPath: dbPath}
	if !instance.AuditLogContains(AuditDeniedMarker) {
		t.Fatal("expected marker in db file")
	}
	if !instance.AuditDeniedFor("edit", "secret.txt") {
		t.Fatal("expected denied kind and title")
	}
	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, []byte("wal "+AuditDeniedMarker+" execute cmd"), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(dbPath)
	instance2 := &Instance{DBPath: dbPath}
	if !instance2.AuditLogContains("execute") {
		t.Fatal("expected marker in wal file")
	}
}

// Feature: 假 Bot getFile／下載
//
//	Scenario: getFile 回傳 path，再下載內容（contract-tests batch7）
func Test_FakeBot_GetFileAndDownload(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	file := bot.RegisterFile(t, "report.pdf", []byte("%PDF-report"))
	got := callBotAPI(ctx, t, bot, "getFile", map[string]any{"file_id": file.FileID})
	result, _ := got["result"].(map[string]any)
	if result["file_path"] != file.FilePath {
		t.Fatalf("getFile = %v", got)
	}
	resp, err := http.Get(bot.URL() + "/file/botTOKEN/" + file.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if string(body) != "%PDF-report" {
		t.Fatalf("download = %q", body)
	}
	if len(bot.ListRequestsNamed("getFile")) != 1 || len(bot.ListRequestsNamed("downloadFile")) != 1 {
		t.Fatalf("requests = %+v", bot.ListRequests())
	}
}

// Feature: 假 inbox feed
//
//	Scenario: operator 與 updates 依腳本回傳（contract-tests batch8）
func Test_FakeInboxFeed_OperatorAndUpdates(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	feed := NewFakeInboxFeed(t)
	feed.SetOperator(99, "bob")
	msg := ObservedText(1, -100777, true, "@bob 開會", true)
	feed.Push(msg)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feed.URL()+"v1/operator", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var op FeedOperator
	if err := json.NewDecoder(resp.Body).Decode(&op); err != nil {
		t.Fatal(err)
	}
	if op.UserID != 99 || op.Username == nil || *op.Username != "bob" {
		t.Fatalf("operator = %+v", op)
	}

	updReq, err := http.NewRequestWithContext(ctx, http.MethodGet, feed.URL()+"v1/updates?offset=0&timeout=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	updResp, err := http.DefaultClient.Do(updReq)
	if err != nil {
		t.Fatal(err)
	}
	defer updResp.Body.Close()
	var body struct {
		Messages   []ObservedMessage `json:"messages"`
		NextOffset int64             `json:"next_offset"`
	}
	if err := json.NewDecoder(updResp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if len(body.Messages) != 1 || body.Messages[0].ChatID != -100777 || body.NextOffset != 1 {
		t.Fatalf("updates = %+v", body)
	}
	if feed.PollCount() < 1 {
		t.Fatal("expected at least one poll")
	}
}

// Feature: 收件匣設定輔助
//
//	Scenario: EnableInbox 寫入 user_client_configured 與白名單
func Test_EnableInbox_MutatesConfig(t *testing.T) {
	config := map[string]any{}
	EnableInboxLabeled(
		[]map[string]any{{"chat_id": int64(111), "label": "小美"}},
		[]map[string]any{{"chat_id": int64(-100777)}},
	)(config)
	inbox := config["inbox"].(map[string]any)
	if inbox["user_client_configured"] != true || inbox["advice_enabled"] != false {
		t.Fatalf("inbox = %v", inbox)
	}
	dm := inbox["dm_whitelist"].([]map[string]any)
	if dm[0]["chat_id"] != int64(111) || dm[0]["label"] != "小美" {
		t.Fatalf("dm = %v", dm)
	}
	times, ok := inbox["digest_times"].([]any)
	if !ok || len(times) != 1 {
		t.Fatalf("digest_times = %v, want one HH:MM from DigestTimesForForceWindow", inbox["digest_times"])
	}
	slot, _ := times[0].(string)
	if len(slot) != 5 || slot[2] != ':' {
		t.Fatalf("digest_times[0] = %q, want HH:MM", slot)
	}
}

// Feature: digest 視窗與訊息時間不依賴牆鐘小時
//
//	Scenario: 固定「現在＝12:31」時，新 digest_times 讓訊息落在視窗內；舊 12:30／20:00 則落在外面
func Test_DigestWindow_MessageInsideForceWindow_At1231(t *testing.T) {
	loc := InboxSchedulerLoc()
	now := time.Date(2026, 11, 22, 12, 31, 0, 0, loc)
	msg := ObservedMessageTime(now)
	times := DigestTimesForForceWindow(now)
	if len(times) != 1 || times[0] != "09:31" {
		t.Fatalf("DigestTimesForForceWindow(12:31) = %v, want [09:31]", times)
	}
	prevNew := PreviousDigestSlotStart(now)
	if !msg.After(prevNew) {
		t.Fatalf("message %s must be after new window start %s", msg.Format(time.RFC3339), prevNew.Format(time.RFC3339))
	}
	// Old EnableInbox fixture: digest_times 12:30／20:00 → previous slot at 12:31 is 12:30.
	prevOld := time.Date(2026, 11, 22, 12, 30, 0, 0, loc)
	if !msg.Before(prevOld) {
		t.Fatalf("old fixture at 12:31: message %s must be before window start %s", msg.Format(time.RFC3339), prevOld.Format(time.RFC3339))
	}
}

// Feature: 主動建議腳本與讀取輔助（contract-tests batch9）
func Test_AdviceScriptRules_AndHelpers(t *testing.T) {
	suggest := AdviceSuggestRule()
	if suggest.Match != adviceAnalyzeMatch || !strings.Contains(suggest.Actions[0].Reply, `"decision":"suggest"`) {
		t.Fatalf("suggest = %+v", suggest)
	}
	skip := AdviceSkipRule()
	if !strings.Contains(skip.Actions[0].Reply, `"decision":"skip"`) {
		t.Fatalf("skip = %+v", skip)
	}
	dup := AdviceDuplicateRule(20)
	if !strings.Contains(dup.Actions[0].Reply, `"duplicate_of":20`) {
		t.Fatalf("dup = %+v", dup)
	}
	reeval := ReevalResolvedRule()
	if reeval.Match != adviceReevalMatch || !strings.Contains(reeval.Actions[0].Reply, `"decision":"resolved"`) {
		t.Fatalf("reeval = %+v", reeval)
	}
	group := GroupReevalUpdateRule(1275841, 96, "廠商補充 ErrorCode 99")
	if group.Match != adviceGroupMatch || !strings.Contains(group.Actions[0].Reply, `"message_id":1275841`) {
		t.Fatalf("group = %+v", group)
	}
	out := ObservedOutgoing(510, -100, true, "已回覆對方")
	if !out.Outgoing || out.Text == nil || *out.Text != "已回覆對方" {
		t.Fatalf("outgoing = %+v", out)
	}
	config := map[string]any{}
	EnableInboxAdvice([]int64{111}, []int64{-100777})(config)
	inbox := config["inbox"].(map[string]any)
	if inbox["advice_enabled"] != true {
		t.Fatalf("advice_enabled = %v", inbox["advice_enabled"])
	}
	listing := map[string]any{
		"advice": []any{
			map[string]any{"id": float64(20), "summary": "摘要"},
		},
	}
	items := ReadAdviceList(t, listing)
	if len(items) != 1 || items[0]["id"] != float64(20) {
		t.Fatalf("ReadAdviceList = %v", items)
	}
}

// Feature: 假外部 MCP
//
//	Scenario: 記錄 tools/call 並依腳本回傳（contract-tests batch7）
func Test_FakeMCP_RecordsCallsAndScripts(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	mcp := NewFakeMCP(t)
	mcp.SetScripts([]MCPToolScript{{Match: "create_task", ResultJSON: map[string]any{"id": "EXT-9"}}})
	mcp.RequireAuth("secret-token")
	client := &mcpclient.Client{
		URL:     mcp.URL(),
		Headers: map[string]string{"Authorization": "Bearer secret-token"},
	}
	if err := client.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil || len(tools) == 0 {
		t.Fatalf("ListTools = %v, %v", tools, err)
	}
	result, err := client.CallTool(ctx, "create_task", map[string]any{"name": "報價"})
	if err != nil || !strings.Contains(result.Text, "EXT-9") {
		t.Fatalf("CallTool = %+v, %v", result, err)
	}
	call := mcp.WaitCall(t, "create_task", unitTestTimeout)
	if call.Arguments["name"] != "報價" {
		t.Fatalf("args = %+v", call.Arguments)
	}
}

// Feature: 心跳／活躍時段／HEARTBEAT.md／追蹤到期／送檔（contract-tests batch10）
//
//	Scenario: 固定「現在＝12:31」的活躍時段覆蓋與排除計算
func Test_ActiveHours_AroundAndExcluding_At1231(t *testing.T) {
	loc := InboxSchedulerLoc()
	now := time.Date(2026, 11, 22, 12, 31, 0, 0, loc)
	around := ActiveHoursAround(now, time.Hour, time.Hour)
	if around != "11:31-13:31" {
		t.Fatalf("ActiveHoursAround(12:31) = %q, want 11:31-13:31", around)
	}
	inside, err := ActiveHoursContains(around, "12:31")
	if err != nil || !inside {
		t.Fatalf("12:31 inside %s: %v, %v", around, inside, err)
	}
	excluding := ActiveHoursExcluding(now)
	if excluding != "15:31-16:31" {
		t.Fatalf("ActiveHoursExcluding(12:31) = %q, want 15:31-16:31", excluding)
	}
	outside, err := ActiveHoursContains(excluding, "12:31")
	if err != nil || outside {
		t.Fatalf("12:31 must be outside %s: %v, %v", excluding, outside, err)
	}
	cases := []struct {
		window, local string
		want          bool
	}{
		{"08:00-23:00", "08:00", true},
		{"08:00-23:00", "23:00", false},
		{"22:00-06:00", "22:00", true},
		{"22:00-06:00", "06:00", false},
		{"22:00-06:00", "12:00", false},
		{"22:00-06:00", "23:30", true},
		{"22:00-06:00", "05:59", true},
	}
	for _, tc := range cases {
		got, err := ActiveHoursContains(tc.window, tc.local)
		if err != nil || got != tc.want {
			t.Fatalf("%s @ %s = %v, %v; want %v", tc.window, tc.local, got, err, tc.want)
		}
	}
	if _, err := ActiveHoursContains("09:00-09:00", "09:00"); err == nil {
		t.Fatal("equal start/end must error")
	}
}

func Test_EnableHeartbeat_AndWriteHeartbeatMD(t *testing.T) {
	config := map[string]any{}
	ComposeConfig(
		SetSchedulerConfig(1),
		EnableHeartbeat(1, "11:00-13:00"),
	)(config)
	hb := config["heartbeat"].(map[string]any)
	if hb["enabled"] != true || hb["interval_minutes"] != 1 || hb["active_hours"] != "11:00-13:00" {
		t.Fatalf("heartbeat = %v", hb)
	}
	dir := t.TempDir()
	WriteHeartbeatMD(t, dir, "# Heartbeat\n- check mail\n")
	got := ReadHeartbeatMD(t, dir)
	if !strings.Contains(got, "- check mail") {
		t.Fatalf("HEARTBEAT.md = %q", got)
	}
	ok := HeartbeatOKRule()
	if ok.Match != HeartbeatPromptMarker || ok.Actions[0].Reply != "HEARTBEAT_OK" {
		t.Fatalf("HeartbeatOKRule = %+v", ok)
	}
}

func Test_ForceFollowupDue_UpdatesNextRun(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "t.db")
	schema := `CREATE TABLE followups (
  id INTEGER PRIMARY KEY,
  title TEXT NOT NULL,
  prompt TEXT NOT NULL,
  chat_id TEXT NOT NULL,
  message_thread_id TEXT,
  agent_type TEXT NOT NULL,
  agent_model TEXT,
  project_id INTEGER,
  next_run TEXT NOT NULL,
  interval_seconds INTEGER NOT NULL DEFAULT 300,
  attempt_count INTEGER NOT NULL DEFAULT 0,
  status TEXT NOT NULL DEFAULT 'active',
  result_summary TEXT,
  brain_notified INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
INSERT INTO followups (id, title, prompt, chat_id, agent_type, next_run, interval_seconds)
VALUES (1, 't', 'p', '1001', 'fake', '2099-01-01 00:00:00', 60),
       (2, 't', 'p', '1001', 'fake', '2099-01-01 08:00:00+08:00', 60);`
	if _, err := RunSQL(dbPath, schema); err != nil {
		t.Fatalf("create: %v", err)
	}
	inst := &Instance{DBPath: dbPath}
	if got := FollowupNextRun(t, inst, 1); got != "2099-01-01 00:00:00" {
		t.Fatalf("before = %q", got)
	}
	ForceFollowupDue(t, inst, 1)
	ForceFollowupDue(t, inst, 2)
	if got := FollowupNextRun(t, inst, 1); got != "1970-01-01 00:00:00" || !IsFollowupEpoch(got) {
		t.Fatalf("UTC text after ForceFollowupDue = %q", got)
	}
	if got := FollowupNextRun(t, inst, 2); got != "1970-01-01 08:00:00+08:00" || !IsFollowupEpoch(got) {
		t.Fatalf("+08:00 text after ForceFollowupDue = %q", got)
	}
	if IsFollowupEpoch("2099-01-01 00:00:00") || IsFollowupEpoch("2026-08-01 09:00:00+08:00") || IsFollowupEpoch("") {
		t.Fatal("IsFollowupEpoch accepted a time that is not the epoch")
	}
	id, err := ParseFollowupID("已建立 followup F-42。\nS-42 t")
	if err != nil || id != 42 {
		t.Fatalf("ParseFollowupID = %d, %v", id, err)
	}
}

func Test_FakeBot_ListSentDocuments_CapturesMultipart(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("chat_id", "1001")
	_ = writer.WriteField("caption", "報告")
	part, err := writer.CreateFormFile("document", "out.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("%PDF-contract")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, bot.URL()+"/bot123:ABC/sendDocument", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	docs := bot.ListSentDocuments(1001)
	if len(docs) != 1 || docs[0].FileName != "out.pdf" || string(docs[0].Content) != "%PDF-contract" || docs[0].Caption != "報告" {
		t.Fatalf("docs = %+v", docs)
	}
}

// Feature: harness batch11 helpers
//
//	Scenario: AgentProfile 決定 agent 所用 Provider 的 kind，該 kind 預設 Provider 改跑假 agent
func Test_FillConfig_WritesAgentProfile(t *testing.T) {
	agent := NewFakeAgent(t, t.TempDir())
	instance := &Instance{Port: 9, MCPToken: "tok", Agent: agent}
	config := map[string]any{"brain": map[string]any{}, "providers": []any{
		map[string]any{"id": float64(7), "kind": "cursor", "name": "Cursor (2)"},
		map[string]any{"id": float64(4), "kind": "cursor", "name": "Cursor"},
	}}
	instance.fillConfig(config, Options{
		ChatID: 1, UserID: 1, Agent: agent, AgentNames: []string{"cursor"}, AgentProfile: "cursor",
	})
	agents := config["agents"].(map[string]any)
	row := agents["cursor"].(map[string]any)
	provider := config["providers"].([]any)[1].(map[string]any)
	if row["provider_id"] != 4 || provider["command"] != agent.Command || config["providers"].([]any)[0].(map[string]any)["command"] != nil {
		t.Fatalf("agent = %v providers = %v", row, config["providers"])
	}
	if added := AddProvider(config, "codex", "Codex (2)", agent); added != 8 || len(config["providers"].([]any)) != 3 {
		t.Fatalf("added %d providers = %v", added, config["providers"])
	}
	if brain := config["brain"].(map[string]any); brain["agent"] != "cursor" {
		t.Fatalf("brain.agent = %v", brain["agent"])
	}
}

func Test_ScheduleDraftAndSuggestRules_MatchMarkers(t *testing.T) {
	draft := ScheduleDraftReplyRule(`{"title":"寫週報"}`)
	if draft.Match != ScheduleDraftPromptMarker || draft.Actions[0].Reply == "" {
		t.Fatalf("draft rule = %+v", draft)
	}
	decline := ScheduleDraftDeclineRule("看不出時間")
	if !strings.Contains(decline.Actions[0].Reply, "看不出時間") {
		t.Fatalf("decline = %+v", decline)
	}
	suggest := ConnectorSuggestReplyRule(DefaultConnectorSuggestion())
	if suggest.Match != ConnectorSuggestPromptMarker {
		t.Fatalf("suggest match = %q", suggest.Match)
	}
	if !strings.Contains(suggest.Actions[0].Reply, `"create_tool":"create_task"`) {
		t.Fatalf("suggestion = %s", suggest.Actions[0].Reply)
	}
}

func Test_DateHelpers(t *testing.T) {
	next, err := AddDays("2026-11-22", 1)
	if err != nil || next != "2026-11-23" {
		t.Fatalf("AddDays = %q %v", next, err)
	}
	friday, err := NextWeekdayOnOrAfter("2026-11-22", time.Friday) // Sunday
	if err != nil || friday != "2026-11-27" {
		t.Fatalf("NextWeekday Friday = %q %v", friday, err)
	}
}

func Test_SeedCLIModels_WritesRows(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "t.db")
	schema := `CREATE TABLE agent_models (
  profile TEXT NOT NULL, model_id TEXT NOT NULL, label TEXT NOT NULL DEFAULT '',
  source TEXT NOT NULL, fetched_at TEXT NOT NULL DEFAULT (datetime('now')),
  enabled INTEGER NOT NULL DEFAULT 1, PRIMARY KEY (profile, model_id)
);`
	if _, err := RunSQL(dbPath, schema); err != nil {
		t.Fatalf("create: %v", err)
	}
	inst := &Instance{DBPath: dbPath}
	inst.SeedCLIModels(t, "agy", []ModelSeed{
		{ID: "model-a", Label: "A", Enabled: false},
		{ID: "model-b", Label: "B", Enabled: true},
	})
	out := ExecSQL(t, inst, `SELECT model_id||'|'||label||'|'||enabled||'|'||source FROM agent_models WHERE profile='agy' ORDER BY model_id;`)
	if !strings.Contains(out, "model-a|A|0|cli") || !strings.Contains(string(mustReadAllModels(t, dbPath)), "model-b|B|1|cli") {
		// Prefer listing both rows via a second query for clarity.
		all := ExecSQL(t, inst, `SELECT group_concat(model_id||'|'||label||'|'||enabled||'|'||source, ';') FROM agent_models WHERE profile='agy';`)
		if !strings.Contains(all, "model-a|A|0|cli") || !strings.Contains(all, "model-b|B|1|cli") {
			t.Fatalf("rows = %q (first=%q)", all, out)
		}
	}
}

func mustReadAllModels(t *testing.T, dbPath string) string {
	t.Helper()
	lines, err := RunSQL(dbPath, `SELECT group_concat(model_id||'|'||label||'|'||enabled||'|'||source, ';') FROM agent_models;`)
	if err != nil {
		t.Fatalf("read models: %v", err)
	}
	return strings.Join(lines, "\n")
}

// Feature: 假 agent 的腳本檔
//
//	Scenario: 假 agent 正在讀腳本檔的瞬間換腳本，換腳本會等它讀完，而不是失敗（task-extraction-flake-repro: Task extraction fallback is verified deterministically）
//	  Given 腳本檔被另一個行程開著讀取（Windows 上不能對開著的檔案做 rename 覆寫），300 毫秒後放開
//	  When 換腳本
//	  Then 換腳本成功，檔案內容是新腳本；等了至少約 300 毫秒
func Test_FakeAgent_ReplaceScript_WaitsForAReader(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to rename over an open file")
	}
	directory := t.TempDir()
	agent := &FakeAgent{ScriptPath: filepath.Join(directory, "agent-script.json")}
	if err := agent.replaceScript(Script{Rules: []Rule{{Match: "old"}}}); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(agent.ScriptPath)
	if err != nil {
		t.Fatal(err)
	}
	released := time.AfterFunc(300*time.Millisecond, func() { _ = reader.Close() })
	// a reader still open when the test fails early would make the removal of the temporary directory fail on Windows
	t.Cleanup(func() {
		released.Stop()
		_ = reader.Close()
	})
	started := time.Now()

	replaceErr := agent.replaceScript(Script{Rules: []Rule{{Match: "new"}}})

	script, readErr := agentscript.ReadScript(agent.ScriptPath)
	if replaceErr != nil || readErr != nil || len(script.Rules) != 1 || script.Rules[0].Match != "new" {
		t.Fatalf("replace: %v, read: %v, script: %+v", replaceErr, readErr, script)
	}
	if waited := time.Since(started); waited < 250*time.Millisecond {
		t.Fatalf("replaced after %v while the file was open", waited)
	}
}

// Feature: 契約測試的設定
//
//	Scenario: 測試沒指定提醒時段時送提醒不受時段限制，有指定時照指定的
//	  Given 帶產品預設時段 08:00-21:00 的範本設定
//	  When fillConfig 之後，一份不改時段、一份套用指定 11:00-13:00 的 MutateConfig
//	  Then 前者 active_hours 是空字串（全天），後者是 11:00-13:00
func Test_FillConfig_RemindsAllDayUnlessTheTestSetsHours(t *testing.T) {
	instance := &Instance{Port: 1, MCPToken: MCPToken}
	template := func() map[string]any {
		return map[string]any{"heartbeat": map[string]any{"enabled": true, "interval_minutes": 30, "active_hours": "08:00-21:00"}}
	}
	options := Options{ChatID: DefaultChatID, UserID: DefaultUserID, Agent: &FakeAgent{}}
	unspecified, specified := template(), template()

	instance.fillConfig(unspecified, options)
	instance.fillConfig(specified, options)
	EnableHeartbeat(1, "11:00-13:00")(specified)

	got := unspecified["heartbeat"].(map[string]any)
	if got["active_hours"] != "" || got["enabled"] != true || got["interval_minutes"] != 30 {
		t.Fatalf("heartbeat without hours of its own = %v", got)
	}
	if hours := specified["heartbeat"].(map[string]any)["active_hours"]; hours != "11:00-13:00" {
		t.Fatalf("specified hours = %v", hours)
	}
}

// 隔離環境把子程序的家目錄指到暫存資料夾：USERPROFILE、HOME、HOMEDRIVE+HOMEPATH 都不指向這台電腦真實的家目錄。
func Test_BuildIsolatedEnv_HomeIsTheTemporaryDirectory(t *testing.T) {
	realHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", realHome)
	t.Setenv("HOMEDRIVE", "Z:")
	t.Setenv("HOMEPATH", `\real`)
	home := t.TempDir()

	values := map[string][]string{}
	for _, entry := range buildIsolatedEnv(home, "http://127.0.0.1:1", "") {
		name, value, _ := strings.Cut(entry, "=")
		values[strings.ToUpper(name)] = append(values[strings.ToUpper(name)], value)
	}

	for _, name := range []string{"USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA"} {
		if got := values[name]; len(got) != 1 || got[0] != home {
			t.Errorf("%s = %q, want only %q", name, got, home)
		}
	}
	if volume := filepath.VolumeName(home); volume != "" {
		if drive, path := values["HOMEDRIVE"], values["HOMEPATH"]; len(drive) != 1 || drive[0] != volume || len(path) != 1 || drive[0]+path[0] != home {
			t.Errorf("HOMEDRIVE = %q, HOMEPATH = %q, want %q", drive, path, home)
		}
	}
}

// Feature: 假 Bot API 的私聊主題
//
//	Scenario: 主題模式預設關；指定的主題寫不進去；建立可以被拒
//	  Given 一個假 bot
//	  When 打開主題模式、弄壞主題 5000、讓建立被拒
//	  Then getMe 先後回 false 與 true；送進 5000 回 400，別的主題照常；createForumTopic 回指定的錯誤，恢復後照常
func Test_FakeBot_HomeTopicSwitches(t *testing.T) {
	ctx := NewContext(t, unitTestTimeout)
	bot := NewFakeBot(t)
	mode := func() any {
		result, _ := askBotAPI(ctx, t, bot, "getMe", nil)["result"].(map[string]any)
		return result["has_topics_enabled"]
	}

	off := mode()
	bot.SetTopicsMode(true)
	on := mode()
	bot.BreakTopic("5000")
	broken := askBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": int64(1001), "message_thread_id": int64(5000), "text": "x"})
	other := askBotAPI(ctx, t, bot, "sendMessage", map[string]any{"chat_id": int64(1001), "message_thread_id": int64(5001), "text": "x"})
	bot.RefuseTopics("Bad Request: BOT_TOPIC_WRONG_HOME")
	refused := askBotAPI(ctx, t, bot, "createForumTopic", map[string]any{"chat_id": int64(1001), "name": "收件匣"})
	bot.RefuseTopics("")
	made := askBotAPI(ctx, t, bot, "createForumTopic", map[string]any{"chat_id": int64(1001), "name": "收件匣"})

	if off != false || on != true || broken["ok"] != false || other["ok"] != true || refused["ok"] != false || made["ok"] != true {
		t.Fatalf("mode %v %v, broken %v, other %v, refused %v, made %v", off, on, broken, other, refused, made)
	}
}
