package harness

import (
	"encoding/json"
	"fmt"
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
)

// Script and its parts are the fake agent's per-test behavior.
type (
	Script        = agentscript.Script
	Rule          = agentscript.Rule
	Action        = agentscript.Action
	Call          = agentscript.Call
	PermissionAsk = agentscript.PermissionAsk
)

var (
	agentBuildOnce sync.Once
	agentBuildDir  string
	agentBuildPath string
	errAgentBuild  error
)

// Cleanup removes artifacts shared across tests; call it from TestMain.
func Cleanup() {
	if agentBuildDir != "" {
		_ = os.RemoveAll(agentBuildDir)
	}
}

// BuildFakeAgent builds cmd/fakeagent once per test process and returns the executable path.
func BuildFakeAgent() (string, error) {
	agentBuildOnce.Do(func() {
		buildDir, err := os.MkdirTemp("", "telebrain-fakeagent-")
		if err != nil {
			errAgentBuild = fmt.Errorf("create fakeagent build dir: %w", err)
			return
		}
		agentBuildDir = buildDir
		executableName := "fakeagent"
		if runtime.GOOS == "windows" {
			executableName += ".exe"
		}
		outputPath := filepath.Join(buildDir, executableName)
		_, sourceFile, _, _ := runtime.Caller(0)
		moduleRoot := filepath.Dir(filepath.Dir(sourceFile))
		command := exec.Command("go", "build", "-o", outputPath, "./cmd/fakeagent")
		command.Dir = moduleRoot
		if output, err := command.CombinedOutput(); err != nil {
			errAgentBuild = fmt.Errorf("build fakeagent: %w\n%s", err, output)
			return
		}
		agentBuildPath = outputPath
	})
	return agentBuildPath, errAgentBuild
}

// InstallFakeCommand puts a copy of the fake agent in directory under the command name, so that it is found on PATH
// as that agent CLI.
func InstallFakeCommand(t testing.TB, directory, name string) {
	t.Helper()
	source, err := BuildFakeAgent()
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read the fake agent: %v", err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(directory, name), content, 0o755); err != nil {
		t.Fatalf("install the fake %s: %v", name, err)
	}
}

// FakeAgent is the ACP agent a telebrain instance is configured to spawn. The
// script is re-read on every prompt, so tests may change it while running.
type FakeAgent struct {
	Command    string
	ScriptPath string
	LogPath    string
	// HoldScript, when set, makes each agent process keep the script file open that long whenever it reads it.
	HoldScript time.Duration

	mutex   sync.Mutex
	cleared []agentscript.LogEntry
}

// NewFakeAgent prepares an agent whose files live in directory.
func NewFakeAgent(t testing.TB, directory string) *FakeAgent {
	t.Helper()
	command, err := BuildFakeAgent()
	if err != nil {
		t.Fatal(err)
	}
	agent := &FakeAgent{
		Command:    command,
		ScriptPath: filepath.Join(directory, "agent-script.json"),
		LogPath:    filepath.Join(directory, "agent-log.jsonl"),
	}
	agent.SetScript(t, Script{})
	return agent
}

// Args are the command-line arguments the agent configuration must carry.
func (agent *FakeAgent) Args() []string {
	arguments := []string{"--script", agent.ScriptPath, "--log", agent.LogPath}
	if agent.HoldScript > 0 {
		arguments = append(arguments, "--hold-script-ms", strconv.Itoa(int(agent.HoldScript.Milliseconds())))
	}
	return arguments
}

// SetScript replaces the script atomically.
func (agent *FakeAgent) SetScript(t testing.TB, script Script) {
	t.Helper()
	if err := agent.replaceScript(script); err != nil {
		t.Fatal(err)
	}
}

// scriptReplaceTimeout and scriptReplaceRetry bound and pace the wait for an agent that has the script file open.
const (
	scriptReplaceTimeout = 10 * time.Second
	scriptReplaceRetry   = 5 * time.Millisecond
)

// replaceScript writes script to a temporary file and renames it over the script file. Windows refuses to replace a
// file another process has open, as an agent process does while it reads the script, so the rename is retried until
// the reader lets go.
func (agent *FakeAgent) replaceScript(script Script) error {
	encoded, err := json.Marshal(script)
	if err != nil {
		return fmt.Errorf("marshal script: %w", err)
	}
	temporaryPath := agent.ScriptPath + ".tmp"
	if err := os.WriteFile(temporaryPath, encoded, 0o644); err != nil {
		return fmt.Errorf("write script: %w", err)
	}
	deadline := time.Now().Add(scriptReplaceTimeout)
	for {
		err := os.Rename(temporaryPath, agent.ScriptPath)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("replace script: %w", err)
		}
		time.Sleep(scriptReplaceRetry)
	}
}

// ReadLog returns every entry the agent has written.
func (agent *FakeAgent) ReadLog() []agentscript.LogEntry {
	entries, _ := agentscript.ReadLog(agent.LogPath)
	return entries
}

// ListPrompts returns the prompt texts received so far.
func (agent *FakeAgent) ListPrompts() []string {
	var prompts []string
	for _, entry := range agent.ReadLog() {
		if entry.Kind == agentscript.KindPrompt {
			prompts = append(prompts, entry.Text)
		}
	}
	return prompts
}

// AgentSession is one ACP session the fake agent opened and the prompts it received, in order.
type AgentSession struct {
	ID      string
	Cwd     string
	Prompts []string
}

// ListSessions returns the sessions in the order they were opened, each with its prompts.
func (agent *FakeAgent) ListSessions() []AgentSession {
	var sessions []AgentSession
	positions := map[string]int{}
	for _, entry := range agent.ReadLog() {
		switch entry.Kind {
		case agentscript.KindSession:
			if _, isKnown := positions[entry.Session]; !isKnown {
				positions[entry.Session] = len(sessions)
				sessions = append(sessions, AgentSession{ID: entry.Session, Cwd: entry.Cwd})
			}
		case agentscript.KindPrompt:
			if position, isKnown := positions[entry.Session]; isKnown {
				sessions[position].Prompts = append(sessions[position].Prompts, entry.Text)
			}
		}
	}
	return sessions
}

// ListCancels returns the session ids that received session/cancel, in order.
func (agent *FakeAgent) ListCancels() []string {
	var sessionIDs []string
	for _, entry := range agent.ReadLog() {
		if entry.Kind == agentscript.KindCancel {
			sessionIDs = append(sessionIDs, entry.Session)
		}
	}
	return sessionIDs
}

// ListPromptedSessions returns the sessions that received at least one prompt; a session telebrain
// opens only to probe the agent at startup is left out.
func (agent *FakeAgent) ListPromptedSessions() []AgentSession {
	var prompted []AgentSession
	for _, session := range agent.ListSessions() {
		if len(session.Prompts) > 0 {
			prompted = append(prompted, session)
		}
	}
	return prompted
}

// ListToolResults returns the results of MCP calls the agent made for tool.
func (agent *FakeAgent) ListToolResults(tool string) []agentscript.LogEntry {
	var results []agentscript.LogEntry
	for _, entry := range agent.ReadLog() {
		if entry.Kind == agentscript.KindToolResult && entry.Tool == tool {
			results = append(results, entry)
		}
	}
	return results
}

// ListResumes returns the session ids the agent was asked to resume, in order.
func (agent *FakeAgent) ListResumes() []string {
	var sessionIDs []string
	for _, entry := range agent.ReadLog() {
		if entry.Kind == agentscript.KindResume {
			sessionIDs = append(sessionIDs, entry.Session)
		}
	}
	return sessionIDs
}

// PermissionResult is one session/request_permission exchange the fake agent logged.
type PermissionResult struct {
	Session string
	Kind    string
	Title   string
	Allowed bool
}

// ListPermissions returns permission decisions in order.
func (agent *FakeAgent) ListPermissions() []PermissionResult {
	var results []PermissionResult
	for _, entry := range agent.ReadLog() {
		if entry.Kind != agentscript.KindPermission {
			continue
		}
		results = append(results, PermissionResult{
			Session: entry.Session, Kind: entry.AskKind, Title: entry.Title, Allowed: !entry.IsError,
		})
	}
	return results
}

// WaitPermission waits until a permission ask with the given kind and title is logged.
func (agent *FakeAgent) WaitPermission(t testing.TB, kind, title string, timeout time.Duration) PermissionResult {
	t.Helper()
	var found PermissionResult
	Eventually(t, timeout, fmt.Sprintf("permission %s %q", kind, title), func() bool {
		for _, result := range agent.ListPermissions() {
			if result.Kind == kind && result.Title == title {
				found = result
				return true
			}
		}
		return false
	})
	return found
}

// ListConfigs returns session/set_config_option values the agent recorded (Tool=configId, Text=value).
func (agent *FakeAgent) ListConfigs(configID string) []agentscript.LogEntry {
	var entries []agentscript.LogEntry
	for _, entry := range agent.ReadLog() {
		if entry.Kind == agentscript.KindConfig && (configID == "" || entry.Tool == configID) {
			entries = append(entries, entry)
		}
	}
	return entries
}

// PermissionAskRule builds a rule that asks for permission then replies with text.
func PermissionAskRule(match, kind, title, reply string) Rule {
	return Rule{Match: match, Actions: []Action{
		{Ask: &PermissionAsk{Kind: kind, Title: title}},
		{Reply: reply},
	}}
}

// PermissionAskPathRule asks for permission with rawInput.file_path set to path.
func PermissionAskPathRule(match, kind, path, reply string) Rule {
	return Rule{Match: match, Actions: []Action{
		{Ask: &PermissionAsk{Kind: kind, Title: path, Path: path}},
		{Reply: reply},
	}}
}

// ReadFullLog returns every entry the agent has written, including those ClearLog removed from ReadLog.
func (agent *FakeAgent) ReadFullLog() []agentscript.LogEntry {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	return append(append([]agentscript.LogEntry(nil), agent.cleared...), agent.ReadLog()...)
}

// ClearLog truncates the agent log so later assertions ignore earlier traffic; ReadFullLog still returns it.
func (agent *FakeAgent) ClearLog(t testing.TB) {
	t.Helper()
	agent.mutex.Lock()
	defer agent.mutex.Unlock()
	agent.cleared = append(agent.cleared, agent.ReadLog()...)
	if err := os.WriteFile(agent.LogPath, nil, 0o644); err != nil {
		t.Fatalf("clear agent log: %v", err)
	}
}

// WaitPrompt waits for a prompt containing substring and returns it.
func (agent *FakeAgent) WaitPrompt(t testing.TB, substring string, timeout time.Duration) string {
	t.Helper()
	var found string
	Eventually(t, timeout, fmt.Sprintf("agent prompt containing %q", substring), func() bool {
		for _, prompt := range agent.ListPrompts() {
			if strings.Contains(prompt, substring) {
				found = prompt
				return true
			}
		}
		return false
	})
	return found
}
