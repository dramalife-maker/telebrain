package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// FakeAgent is the ACP agent a telebrain instance is configured to spawn. The
// script is re-read on every prompt, so tests may change it while running.
type FakeAgent struct {
	Command    string
	ScriptPath string
	LogPath    string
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
	return []string{"--script", agent.ScriptPath, "--log", agent.LogPath}
}

// SetScript replaces the script atomically.
func (agent *FakeAgent) SetScript(t testing.TB, script Script) {
	t.Helper()
	encoded, err := json.Marshal(script)
	if err != nil {
		t.Fatalf("marshal script: %v", err)
	}
	temporaryPath := agent.ScriptPath + ".tmp"
	if err := os.WriteFile(temporaryPath, encoded, 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	if err := os.Rename(temporaryPath, agent.ScriptPath); err != nil {
		t.Fatalf("replace script: %v", err)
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

// ClearLog truncates the agent log so later assertions ignore earlier traffic.
func (agent *FakeAgent) ClearLog(t testing.TB) {
	t.Helper()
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
