package codex_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/codex"
	"telebrain/services/agent/proc"
)

// Feature: 經 cmd.exe 啟動的 codex
//
//	Scenario: npm 安裝的 codex.cmd 經 cmd.exe 執行時，prompt 裡的指令不會被執行（codex-untrusted-sandbox 1.5）
//	  Given 以 .cmd 轉呼叫假 codex 的指令，與一段想讓 cmd.exe 建立標記檔的 prompt
//	  When 在一般回合與隔離分析回合各送一次
//	  Then 沒有建立標記檔；假 codex 從 stdin 收到完整的 prompt；隔離回合隔離旗標的設定值經過 cmd.exe 沒有走樣
func Test_Backend_BatchCommand_PromptRunsNothing(t *testing.T) {
	for name, isolated := range map[string]bool{"ordinary": false, "isolated analysis": true} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil)
			directory := t.TempDir()
			shim := filepath.Join(directory, "codex.cmd")
			if err := os.WriteFile(shim, []byte("@echo off\r\n\""+os.Args[0]+"\" %*\r\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(directory, "injected")
			prompt := "訊息\" & echo x> " + marker + " & rem \"\n第二行"
			options := domain.OpenOptions{Cwd: directory}
			if isolated {
				options = isolatedOptions(directory)
			}
			session, err := codex.NewBackend(shim, nil).Open(t.Context(), options)
			if err != nil {
				t.Fatal(err)
			}

			_, err = session.Prompt(t.Context(), prompt)

			if _, statErr := os.Stat(marker); !os.IsNotExist(statErr) {
				t.Fatalf("a command in the prompt ran: the marker exists (%v)", statErr)
			}
			calls := h.calls()
			if err != nil || len(calls) != 1 || calls[0].Stdin != prompt {
				t.Fatalf("err = %v calls = %q", err, calls)
			}
			if isolated && (!slices.Contains(calls[0].Args, "approval_policy=never") || !slices.Contains(calls[0].Args, "web_search=disabled") || !slices.Contains(calls[0].Args, "read-only")) {
				t.Fatalf("the isolation flags changed on the way through cmd.exe: %q", calls[0].Args)
			}
		})
	}
}

// npmShim writes a codex.cmd that passes its arguments on to the fake codex the way an npm launcher does.
func npmShim(t *testing.T, directory string) string {
	t.Helper()
	shim := filepath.Join(directory, "codex.cmd")
	content := "@ECHO off\r\nSETLOCAL\r\nSET \"_prog=" + os.Args[0] + "\"\r\nendLocal & goto #_undefined_# 2>NUL || title %COMSPEC% & \"%_prog%\"  %*\r\n"
	if err := os.WriteFile(shim, []byte(content), 0o700); err != nil {
		t.Fatal(err)
	}
	return shim
}

// Feature: 經 cmd.exe 啟動的 codex
//
//	Scenario: telebrain 自己組的參數在 codex.cmd 下都放行並原樣送達（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given 經 .cmd 啟動的假 codex，帶 model、effort 與 telebrain 的 MCP 伺服器
//	  When 一般新回合、續接回合、隔離分析回合與握手
//	  Then 每一個都啟動成功，參數裡沒有引號，MCP 的網址與 token 變數名完整
//
// spectra-scenario: go-agent-backends / Ordinary arguments still launch
func Test_Backend_BatchCommand_OwnArgumentsLaunch(t *testing.T) {
	h := newHarness(t, nil)
	directory := t.TempDir()
	backend := codex.NewBackend(npmShim(t, directory), nil)
	model, effort := "gpt-5.5", "high"
	ordinary := domain.OpenOptions{Cwd: directory, Model: &model, Effort: &effort, MCPServers: []domain.MCPServer{
		{Name: "telebrain", URL: "http://127.0.0.1:8765/mcp", Token: "t"}, {Name: "todo-tools", URL: "http://127.0.0.1:8766/mcp", Token: "u"}}}
	isolated := isolatedOptions(directory)

	var errs []error
	for _, open := range []func() (domain.Session, error){
		func() (domain.Session, error) { return backend.Open(t.Context(), ordinary) },
		func() (domain.Session, error) {
			return backend.Resume(t.Context(), "019f35d2-aaaa-7782-b988-c091f486db38", ordinary)
		},
		func() (domain.Session, error) { return backend.Open(t.Context(), isolated) },
	} {
		session, err := open()
		if err == nil {
			_, err = session.Prompt(t.Context(), "hi")
		}
		errs = append(errs, err)
	}
	errs = append(errs, backend.Handshake(t.Context(), directory))

	calls := h.calls()
	if errors.Join(errs...) != nil || len(calls) != 4 {
		t.Fatalf("errors %v, calls %d", errs, len(calls))
	}
	for _, want := range []string{"mcp_servers.telebrain.url=http://127.0.0.1:8765/mcp", "mcp_servers.todo-tools.bearer_token_env_var=TELEBRAIN_MCP_TOKEN_TODO_TOOLS", "model_reasoning_effort=high"} {
		if !slices.Contains(calls[0].Args, want) || !slices.Contains(calls[1].Args, want) {
			t.Errorf("the ordinary turns lack %q: %q / %q", want, calls[0].Args, calls[1].Args)
		}
	}
	for _, call := range calls {
		if strings.Contains(strings.Join(call.Args, " "), `"`) {
			t.Errorf("an argument has a quote: %q", call.Args)
		}
	}
}

// Feature: 經 cmd.exe 啟動的 codex
//
//	Scenario: 模型名稱或 effort 藏指令時不啟動（go-agent-backends: Batch launchers refuse unsafe arguments）
//	  Given 經 .cmd 啟動的假 codex
//	  When model 是 x&echo>injected，或 effort 藏同樣的指令
//	  Then 回 ErrUnsafeBatchLaunch；沒有行程啟動，沒有產生檔案
//
// spectra-scenario: go-agent-backends / Model name with a shell metacharacter
func Test_Backend_BatchCommand_RefusesAnInjectedModel(t *testing.T) {
	injected, plain := "x&echo>injected", "gpt-5.5"
	for name, options := range map[string]domain.OpenOptions{"model": {Model: &injected}, "effort": {Model: &plain, Effort: &injected}, "isolated model": {Model: &injected, IsolatedAnalysis: true}} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil)
			options.Cwd = t.TempDir()
			session, err := codex.NewBackend(npmShim(t, options.Cwd), nil).Open(t.Context(), options)
			if err != nil {
				t.Fatal(err)
			}

			_, err = session.Prompt(t.Context(), "hi")

			if _, statErr := os.Stat(filepath.Join(options.Cwd, "injected")); !os.IsNotExist(statErr) || len(h.calls()) != 0 || !errors.Is(err, proc.ErrUnsafeBatchLaunch) {
				t.Fatalf("err %v, calls %d, marker stat %v", err, len(h.calls()), statErr)
			}
		})
	}
}

// Feature: codex 的工作目錄
//
//	Scenario: 專案資料夾名稱含 & 與空白時，路徑不在參數裡，回合照樣在該資料夾執行（go-agent-backends: Codex runs in the project directory without a path argument）
//	  Given 名稱是 R&D project 的資料夾，經 .cmd 啟動的假 codex
//	  When 在一般回合與隔離分析回合各送一次
//	  Then 都成功；參數不含該路徑；行程工作目錄是該資料夾
//
// spectra-scenario: go-agent-backends / Project with a special character in its folder name
func Test_Backend_ProjectDirectory_IsNotAnArgument(t *testing.T) {
	for name, isolated := range map[string]bool{"ordinary": false, "isolated analysis": true} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, nil)
			project := filepath.Join(t.TempDir(), "R&D project")
			if err := os.Mkdir(project, 0o700); err != nil {
				t.Fatal(err)
			}
			options := domain.OpenOptions{Cwd: project}
			if isolated {
				options = isolatedOptions(project)
			}
			session, err := codex.NewBackend(npmShim(t, t.TempDir()), nil).Open(t.Context(), options)
			if err != nil {
				t.Fatal(err)
			}

			_, err = session.Prompt(t.Context(), "hi")

			calls := h.calls()
			if err != nil || len(calls) != 1 || strings.Contains(strings.Join(calls[0].Args, " "), "R&D") || !sameDirectory(calls[0].Cwd, project) {
				t.Fatalf("err = %v calls = %+v", err, calls)
			}
		})
	}
}
