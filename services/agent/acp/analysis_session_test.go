package acp_test

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

// openCaptured opens a claude-code session against the fake agent and returns the params of each request it received.
func openCaptured(t *testing.T, options domain.OpenOptions) map[string]map[string]any {
	t.Helper()
	_, capturePath := newBackend(t, modeNormal)
	backend := acp.NewBackend(os.Args[0], nil, acp.ClaudeCodeProfile{})
	options.Cwd, options.Gate, options.Mode = t.TempDir(), &fixedGate{}, domain.ModeAuto

	session, err := backend.Open(t.Context(), options)
	if err != nil {
		t.Fatal(err)
	}
	_ = session.Close(t.Context())

	captured, err := os.ReadFile(capturePath)
	if err != nil {
		t.Fatal(err)
	}
	requests := map[string]map[string]any{}
	for _, line := range strings.Split(string(captured), "\n") {
		method, params, found := strings.Cut(line, " ")
		decoded := map[string]any{}
		if found && strings.HasPrefix(method, "session/") && json.Unmarshal([]byte(params), &decoded) == nil {
			requests[method] = decoded
		}
	}
	return requests
}

func decodedJSON(t *testing.T, text string) map[string]any {
	t.Helper()
	decoded := map[string]any{}
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

// Feature: 分析 session 的工具限制
//
//	Scenario: claude-code 的分析 session 拿掉內建工具與設定檔、保留逐次徵詢，並用 default 模式；帶圖片時只留 Read
//	  Given 假 ACP agent
//	  When 開分析 session（不帶與帶圖片）與一般的逐次徵詢 session
//	  Then 分析的 _meta 帶 tools、disallowedTools、settingSources=[] 與 ask ["*"]、不掛 MCP、set_mode 為 default；帶圖片的只開 Read 並列名停用寫入、執行、網路與 MCP；一般 session 沒有這三欄且模式不變
//
// spectra-scenario: inbox-proactive-advice / Tool restrictions reach the adapter session
func Test_Backend_IsolatedAnalysisSession_Table(t *testing.T) {
	const asking = `"settings":{"permissions":{"ask":["*"]}}`
	denied := `["Write","Edit","NotebookEdit","Bash","PowerShell","Monitor","Task","Agent","Glob","Grep","WebFetch","WebSearch","mcp__*"]`
	tests := []struct {
		name     string
		options  domain.OpenOptions
		wantMeta string
		wantMode string
	}{
		{
			name:     "analysis",
			options:  domain.OpenOptions{AskBeforeEveryTool: true, IsolatedAnalysis: true},
			wantMeta: `{"claudeCode":{"options":{` + asking + `,"settingSources":[],"tools":[],"disallowedTools":["*"]}}}`,
			wantMode: "default",
		},
		{
			name:     "analysis with images",
			options:  domain.OpenOptions{AskBeforeEveryTool: true, IsolatedAnalysis: true, ReadsImages: true},
			wantMeta: `{"claudeCode":{"options":{` + asking + `,"settingSources":[],"tools":["Read"],"disallowedTools":` + denied + `}}}`,
			wantMode: "default",
		},
		{
			name:     "other turn that asks before every tool",
			options:  domain.OpenOptions{AskBeforeEveryTool: true},
			wantMeta: `{"claudeCode":{"options":{` + asking + `}}}`,
			wantMode: "acceptEdits",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			requests := openCaptured(t, testCase.options)

			opened := requests["session/new"]
			if meta := opened["_meta"]; !reflect.DeepEqual(meta, any(decodedJSON(t, testCase.wantMeta))) {
				t.Fatalf("_meta = %v, want %s", meta, testCase.wantMeta)
			}
			if servers, _ := opened["mcpServers"].([]any); len(servers) != 0 {
				t.Fatalf("mcpServers = %v", servers)
			}
			if mode := requests["session/set_mode"]["modeId"]; mode != testCase.wantMode {
				t.Fatalf("mode = %v, want %s", mode, testCase.wantMode)
			}
		})
	}
}

// Feature: 同事群組 session 的開啟參數
//
//	Scenario: 只給 MCP 工具的 session 不載入任何設定檔、記憶、連接器與使用者的 MCP，內建工具逐一停用，逐次徵詢，
//	系統提示整個換掉，並用 default 模式
//	  Given 假 ACP agent
//	  When 開 MCPToolsOnly 的 session
//	  Then session/new 的 _meta 與下列完全一致，set_mode 為 default
//
// spectra-scenario: coworker-bot / No owner context in a coworker session
func Test_Backend_MCPToolsOnlySession(t *testing.T) {
	builtIn := `["Agent","AskUserQuestion","Bash","BashOutput","CronCreate","CronDelete","CronList","Edit","EnterPlanMode",` +
		`"EnterWorktree","ExitPlanMode","ExitWorktree","Glob","Grep","KillShell","ListMcpResourcesTool","LSP","Monitor",` +
		`"NotebookEdit","PowerShell","PushNotification","Read","ReadMcpResourceTool","RemoteTrigger","SendMessage","Skill",` +
		`"SlashCommand","Task","TaskCreate","TaskGet","TaskList","TaskOutput","TaskStop","TaskUpdate","TodoWrite",` +
		`"ToolSearch","WebFetch","WebSearch","Workflow","Write"]`
	want := `{"systemPrompt":"intro","claudeCode":{"options":{"settingSources":[],"tools":[],"disallowedTools":` + builtIn + `,"strictMcpConfig":true,` +
		`"settings":{"permissions":{"ask":["*"]},"autoMemoryEnabled":false,"disableClaudeAiConnectors":true,"disableAllHooks":true,"includeGitInstructions":false},` +
		`"env":{"ENABLE_TOOL_SEARCH":"false","CLAUDE_CODE_SESSION_ORIGIN":"claude_ai_chat"}}}}`

	requests := openCaptured(t, domain.OpenOptions{MCPToolsOnly: true, SystemPrompt: "intro"})

	if meta := requests["session/new"]["_meta"]; !reflect.DeepEqual(meta, any(decodedJSON(t, want))) {
		t.Fatalf("_meta = %v", meta)
	}
	if mode := requests["session/set_mode"]["modeId"]; mode != "default" {
		t.Fatalf("mode = %v", mode)
	}
	cursor := acp.NewBackend(os.Args[0], nil, acp.CursorProfile{})
	if _, err := cursor.Open(t.Context(), domain.OpenOptions{MCPToolsOnly: true}); !errors.Is(err, domain.ErrUngatedAgent) {
		t.Fatalf("a profile that cannot ask opened: %v", err)
	}
}
