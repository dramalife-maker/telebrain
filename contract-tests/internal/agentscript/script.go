// Package agentscript defines the script a fake agent follows and the log it
// writes; the harness and cmd/fakeagent share these types.
package agentscript

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// Environment variables that name the script and log files of a fake agent started without flags.
const (
	EnvScript = "FAKEAGENT_SCRIPT"
	EnvLog    = "FAKEAGENT_LOG"
)

const (
	scannerInitialBytes = 64 * 1024
	scannerMaxBytes     = 8 * 1024 * 1024
)

// Script lists rules; the first rule whose Match is a substring of the prompt
// (empty Match matches every prompt) supplies the actions for that prompt.
type Script struct {
	Rules []Rule `json:"rules"`
	// ResumeFail, when non-empty, makes session/resume and session/load return a
	// JSON-RPC error with that message instead of restoring the session.
	ResumeFail string `json:"resume_fail,omitempty"`
	// Initialize changes how initialize is answered: InitializeError or InitializeSilent; empty answers normally.
	Initialize string `json:"initialize,omitempty"`
	// SessionNewDelayMs holds back every session/new, its log entry and its answer, for this many milliseconds.
	SessionNewDelayMs int `json:"session_new_delay_ms,omitempty"`
}

// Values of Script.Initialize.
const (
	// InitializeError answers initialize with a JSON-RPC error.
	InitializeError = "error"
	// InitializeSilent never answers initialize; the agent listens on a loopback port, whose address is the Text of
	// its initialize log entry, until the process ends.
	InitializeSilent = "silent"
)

// Rule is one prompt-matching rule.
type Rule struct {
	Match   string   `json:"match,omitempty"`
	Actions []Action `json:"actions"`
}

// Action is a streamed text reply, an MCP tool call, a permission ask, a delay
// before those steps, or a failure that ends the turn with a JSON-RPC error
// carrying Fail as its message. String values in Call.Args may contain
// {{chat_id}}, replaced by the chat id found in the prompt's leading
// "[chat_id=N thread=T]" tag.
type Action struct {
	Reply   string         `json:"reply,omitempty"`
	Call    *Call          `json:"call,omitempty"`
	Ask     *PermissionAsk `json:"ask,omitempty"`
	Fail    string         `json:"fail,omitempty"`
	DelayMs int            `json:"delay_ms,omitempty"`
}

// PermissionAsk is a session/request_permission the fake agent sends during a turn.
type PermissionAsk struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Path when set is sent as rawInput.file_path and locations[0].path for AdviceReadGate.
	Path string `json:"path,omitempty"`
}

// Call is an MCP tools/call made through the server passed at session/new.
type Call struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
	// RequireAllowed skips the call when the latest permission ask of the turn was rejected.
	RequireAllowed bool `json:"require_allowed,omitempty"`
}

// SelectRule returns the first rule matching prompt, or nil.
func (script Script) SelectRule(prompt string) *Rule {
	for index := range script.Rules {
		if strings.Contains(prompt, script.Rules[index].Match) {
			return &script.Rules[index]
		}
	}
	return nil
}

// Entry kinds written to the log.
const (
	KindPrompt     = "prompt"
	KindInitialize = "initialize"
	KindToolResult = "tool_result"
	KindSession    = "session"
	KindResume     = "resume"
	KindCancel     = "cancel"
	KindPermission = "permission"
	KindConfig     = "config"
)

// LogEntry is one JSON line in the agent log.
type LogEntry struct {
	Kind    string `json:"kind"`
	Session string `json:"session,omitempty"`
	Text    string `json:"text,omitempty"`
	Tool    string `json:"tool,omitempty"`
	Cwd     string `json:"cwd,omitempty"`
	IsError bool   `json:"is_error,omitempty"`
	// AskKind and Title are set for KindPermission; IsError true means the client rejected.
	AskKind string `json:"ask_kind,omitempty"`
	Title   string `json:"title,omitempty"`
	// AtNanos is when the entry was written, in Unix nanoseconds; AppendLog sets it when zero.
	AtNanos int64 `json:"at_ns,omitempty"`
}

// AppendLog writes one entry to the log file.
func AppendLog(path string, entry LogEntry) error {
	if entry.AtNanos == 0 {
		entry.AtNanos = time.Now().UnixNano()
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal log entry: %w", err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log %s: %w", path, err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write log %s: %w", path, err)
	}
	return nil
}

// ReadLog returns all entries; a missing file yields none.
func ReadLog(path string) ([]LogEntry, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open log %s: %w", path, err)
	}
	defer file.Close()

	var entries []LogEntry
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, scannerInitialBytes), scannerMaxBytes)
	for scanner.Scan() {
		var entry LogEntry
		if json.Unmarshal(scanner.Bytes(), &entry) == nil {
			entries = append(entries, entry)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan log %s: %w", path, err)
	}
	return entries, nil
}

// ReadScript loads a script file; a missing file yields an empty script.
func ReadScript(path string) (Script, error) {
	var script Script
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return script, nil
	}
	if err != nil {
		return script, fmt.Errorf("read script %s: %w", path, err)
	}
	if err := json.Unmarshal(content, &script); err != nil {
		return script, fmt.Errorf("decode script %s: %w", path, err)
	}
	return script, nil
}
