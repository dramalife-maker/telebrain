package acp_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Environment variables that turn the test binary into a fake ACP agent.
const (
	fakeAgentEnv   = "TELEBRAIN_TEST_ACP_AGENT"
	fakeCaptureEnv = "TELEBRAIN_TEST_ACP_CAPTURE"
	modeNormal     = "normal"
	modeSilentInit = "silent-init"
	// modeInitError answers initialize with an error and writes a line to stderr.
	modeInitError  = "init-error"
	modeSilentTurn = "silent-turn"
	// modeIgnoreClose keeps running after the input stream closes.
	modeIgnoreClose = "ignore-close"
	// modeSleep is a process that only waits; the fake agent starts it as its child.
	modeSleep = "sleep"
	// fakePIDFileEnv names a file; when set the fake agent starts a child process and writes both process ids to it.
	fakePIDFileEnv = "TELEBRAIN_TEST_ACP_PID_FILE"
)

type fakeMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
}

// runFakeAgent serves ACP over stdio the way the contract tests' fake agent does, until stdin closes.
func runFakeAgent(mode string) {
	if mode == modeSleep {
		time.Sleep(time.Hour)
		return
	}
	if pidFile := os.Getenv(fakePIDFileEnv); pidFile != "" {
		startChild(pidFile)
	}
	var writeMutex sync.Mutex
	send := func(message map[string]any) {
		message["jsonrpc"] = "2.0"
		encoded, _ := json.Marshal(message)
		writeMutex.Lock()
		defer writeMutex.Unlock()
		fmt.Fprintln(os.Stdout, string(encoded))
	}
	update := func(sessionID string, body map[string]any) {
		send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": sessionID, "update": body}})
	}
	capture := func(entry string) {
		path := os.Getenv(fakeCaptureEnv)
		if path == "" {
			return
		}
		file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return
		}
		defer file.Close()
		fmt.Fprintln(file, entry)
	}
	capture("argv " + strings.Join(os.Args[1:], " "))
	permissionReplies := make(chan json.RawMessage, 1)

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var message fakeMessage
		if json.Unmarshal(scanner.Bytes(), &message) != nil {
			continue
		}
		if message.Method == "" && len(message.ID) > 0 && string(message.ID) == `"perm-1"` {
			permissionReplies <- message.Result
			continue
		}
		capture(message.Method + " " + string(message.Params))
		switch message.Method {
		case "initialize":
			if mode == modeSilentInit {
				continue
			}
			if mode == modeInitError {
				fmt.Fprintln(os.Stderr, "please sign in first")
				send(map[string]any{"id": message.ID, "error": map[string]any{"code": -32000, "message": "not authenticated"}})
				continue
			}
			send(map[string]any{"id": message.ID, "result": map[string]any{"protocolVersion": 1, "agentCapabilities": map[string]any{}}})
		case "session/new":
			send(map[string]any{"id": message.ID, "result": map[string]any{"sessionId": "acp-new"}})
		case "session/resume", "session/set_mode", "session/set_config_option":
			send(map[string]any{"id": message.ID, "result": map[string]any{}})
		case "session/prompt":
			go func(message fakeMessage) {
				var params struct {
					SessionID string `json:"sessionId"`
					Prompt    []struct {
						Text string `json:"text"`
					} `json:"prompt"`
				}
				_ = json.Unmarshal(message.Params, &params)
				text := ""
				if len(params.Prompt) > 0 {
					text = params.Prompt[0].Text
				}
				if mode == modeSilentTurn {
					return
				}
				update(params.SessionID, map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]any{"type": "text", "text": "想想"}})
				update(params.SessionID, map[string]any{"sessionUpdate": "tool_call", "toolCallId": "t1", "title": "mcp__telebrain__send_message", "kind": "other"})
				if strings.Contains(text, "ask-permission") {
					send(map[string]any{"id": "perm-1", "method": "session/request_permission", "params": map[string]any{
						"sessionId": params.SessionID,
						"toolCall":  map[string]any{"toolCallId": "t2", "title": "rm -rf", "kind": "execute", "rawInput": map[string]any{"glob": "*.go"}},
						"options": []map[string]any{
							{"optionId": "allow", "name": "Allow", "kind": "allow_once"},
							{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
						},
					}})
					text = "permission:" + string(<-permissionReplies)
				}
				update(params.SessionID, map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": "echo:" + text}})
				result := map[string]any{"stopReason": "end_turn"}
				if strings.Contains(text, "report-usage") {
					result["usage"] = map[string]any{"inputTokens": 11, "outputTokens": 22, "cachedReadTokens": 33, "cachedWriteTokens": 44, "totalTokens": 110}
				}
				send(map[string]any{"id": message.ID, "result": result})
			}(message)
		}
	}
	if mode == modeIgnoreClose {
		time.Sleep(time.Hour)
	}
}

// startChild starts the sleeping child process and writes "<agent pid> <child pid>" to pidFile.
func startChild(pidFile string) {
	child := exec.Command(os.Args[0])
	child.Env = append(os.Environ(), fakeAgentEnv+"="+modeSleep, fakePIDFileEnv+"=")
	if err := child.Start(); err != nil {
		return
	}
	_ = os.WriteFile(pidFile, []byte(fmt.Sprintf("%d %d", os.Getpid(), child.Process.Pid)), 0o600)
}
