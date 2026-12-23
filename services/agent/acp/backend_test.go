package acp_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/agent"
	"telebrain/services/agent/acp"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv(fakeAgentEnv); mode != "" {
		runFakeAgent(mode)
		return
	}
	os.Exit(m.Run())
}

type eventRecorder struct {
	mutex  sync.Mutex
	events []domain.Event
}

func (recorder *eventRecorder) record(event domain.Event) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	recorder.events = append(recorder.events, event)
}

func (recorder *eventRecorder) list() []domain.Event {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	return append([]domain.Event(nil), recorder.events...)
}

type fixedGate struct {
	allow bool
	asks  []domain.PermissionAsk
}

func (gate *fixedGate) Allow(_ context.Context, ask domain.PermissionAsk) bool {
	gate.asks = append(gate.asks, ask)
	return gate.allow
}

// newBackend points a backend at the test binary running as the fake agent in mode.
func newBackend(t *testing.T, mode string, options ...acp.Option) (*acp.Backend, string) {
	t.Helper()
	t.Setenv(fakeAgentEnv, mode)
	capturePath := filepath.Join(t.TempDir(), "capture.log")
	t.Setenv(fakeCaptureEnv, capturePath)
	return acp.NewBackend(os.Args[0], nil, acp.ClaudeCodeProfile{}, options...), capturePath
}

func openOptions(recorder *eventRecorder, gate domain.PermissionGate) domain.OpenOptions {
	return domain.OpenOptions{
		Cwd: os.TempDir(), Mode: domain.ModeAuto, OnEvent: recorder.record, Gate: gate,
		MCPServers: []domain.MCPServer{{Name: "telebrain", URL: "http://127.0.0.1:8765/mcp", Token: "secret"}},
	}
}

func readCapture(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// Feature: ACP agent session
//
//	Scenario: 開啟 session 並完成一輪 prompt（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 以 claude-code profile 啟動的假 agent
//	  When 開啟 session、送出 prompt
//	  Then session/new 帶本機 MCP server 與 bearer token、套用 acceptEdits 模式；串流的思考、工具與文字事件依序送達；回合以 end_turn 結束
func Test_Backend_Open_RunsPromptTurn(t *testing.T) {
	backend, capturePath := newBackend(t, modeNormal)
	recorder := &eventRecorder{}

	session, err := backend.Open(t.Context(), openOptions(recorder, &fixedGate{allow: true}))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = session.Close(context.Background()) })
	finished, promptErr := session.Prompt(t.Context(), "hello")

	if session.ID() != "acp-new" || promptErr != nil || finished.StopReason != "end_turn" {
		t.Fatalf("id=%q finished=%+v err=%v", session.ID(), finished, promptErr)
	}
	events := recorder.list()
	if len(events) != 3 || events[0].Kind != domain.EventThought || events[1].Kind != domain.EventTool ||
		events[1].ToolTitle != "mcp__telebrain__send_message" || events[2].Kind != domain.EventText || events[2].Text != "echo:hello" {
		t.Fatalf("events = %+v", events)
	}
	capture := readCapture(t, capturePath)
	for _, want := range []string{
		`session/new`, `"type":"http"`, `"url":"http://127.0.0.1:8765/mcp"`, `"name":"Authorization"`, `"value":"Bearer secret"`,
		`session/set_mode {"sessionId":"acp-new","modeId":"acceptEdits"}`,
	} {
		if !strings.Contains(capture, want) {
			t.Fatalf("capture lacks %q:\n%s", want, capture)
		}
	}
}

// Feature: ACP agent session
//
//	Scenario: 以既有 session id 恢復（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 假 agent
//	  When 以 id "acp-old" 呼叫 Resume
//	  Then 送出 session/resume 而不是 session/new，session id 維持 "acp-old"
func Test_Backend_Resume_UsesResumeMethod(t *testing.T) {
	backend, capturePath := newBackend(t, modeNormal)

	session, err := backend.Resume(t.Context(), "acp-old", openOptions(&eventRecorder{}, &fixedGate{}))
	if err != nil {
		t.Fatalf("Resume: %v", err)
	}
	t.Cleanup(func() { _ = session.Close(context.Background()) })

	capture := readCapture(t, capturePath)
	if session.ID() != "acp-old" || !strings.Contains(capture, `session/resume {"sessionId":"acp-old"`) || strings.Contains(capture, "session/new") {
		t.Fatalf("id=%q capture:\n%s", session.ID(), capture)
	}
}

// Feature: ACP agent session
//
//	Scenario: 權限徵詢交給 gate 決定（go-telegram-brain: Agent session and brain round trip parity）
//	  Given agent 在回合中徵詢執行 rm -rf（kind execute）
//	  When gate 允許，再換 gate 拒絕重跑
//	  Then agent 分別收到 allow 與 reject 選項，gate 看到 kind、title 與檔名篩選
func Test_Backend_Prompt_AnswersPermissionAsks(t *testing.T) {
	tests := []struct {
		name       string
		allow      bool
		wantOption string
	}{
		{name: "allowed", allow: true, wantOption: `"optionId":"allow"`},
		{name: "rejected", allow: false, wantOption: `"optionId":"reject"`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			backend, _ := newBackend(t, modeNormal)
			recorder, gate := &eventRecorder{}, &fixedGate{allow: testCase.allow}
			session, err := backend.Open(t.Context(), openOptions(recorder, gate))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = session.Close(context.Background()) })

			_, promptErr := session.Prompt(t.Context(), "ask-permission")

			events := recorder.list()
			last := events[len(events)-1]
			if promptErr != nil || !strings.Contains(last.Text, testCase.wantOption) {
				t.Fatalf("err=%v last=%+v", promptErr, last)
			}
			if len(gate.asks) != 1 || gate.asks[0].Kind != "execute" || gate.asks[0].Title != "rm -rf" || gate.asks[0].Glob != "*.go" {
				t.Fatalf("asks = %+v", gate.asks)
			}
		})
	}
}

// Feature: ACP agent session
//
//	Scenario: 逾時回報階段與秒數（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 初始化握手不回應的 agent，與回合不回應的 agent，逾時設為 1 秒
//	  When 開啟 session 或送出 prompt
//	  Then 各回傳 *TimeoutError，階段分別為初始化握手與 prompt 執行
func Test_Backend_Timeouts_ReportPhase(t *testing.T) {
	t.Run("initialization", func(t *testing.T) {
		backend, _ := newBackend(t, modeSilentInit, acp.WithTimeouts(time.Second, time.Minute))

		_, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{}))

		var timeout *domain.TimeoutError
		if !errors.As(err, &timeout) || timeout.Phase != domain.PhaseInitialization || timeout.Seconds != 1 {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("prompt", func(t *testing.T) {
		backend, _ := newBackend(t, modeSilentTurn, acp.WithTimeouts(time.Minute, time.Second))
		session, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{}))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close(context.Background()) })

		_, promptErr := session.Prompt(t.Context(), "hello")

		var timeout *domain.TimeoutError
		if !errors.As(promptErr, &timeout) || timeout.Phase != domain.PhasePrompt || timeout.Seconds != 1 {
			t.Fatalf("err = %v", promptErr)
		}
	})
}

// Feature: ACP agent session
//
//	Scenario: 關閉後不能再用（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 已開啟的 session
//	  When 關閉後再送 prompt
//	  Then Prompt 回傳錯誤
func Test_Session_Prompt_FailsAfterClose(t *testing.T) {
	backend, _ := newBackend(t, modeNormal)
	session, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{allow: true}))
	if err != nil {
		t.Fatal(err)
	}

	closeErr := session.Close(t.Context())
	_, promptErr := session.Prompt(t.Context(), "hello")

	if closeErr != nil || promptErr == nil {
		t.Fatalf("close=%v prompt=%v", closeErr, promptErr)
	}
}

// Feature: ACP agent profile
//
//	Scenario: claude-code 的啟動參數（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 基底參數、已含旗標的基底參數與 bypass 模式
//	  When 呼叫 SpawnArgs
//	  Then 補上 --allowedTools mcp__* 與 --permission-mode，已存在的旗標不重複，模式 id 隨模式變化
func Test_ClaudeCodeProfile_SpawnArgs_Table(t *testing.T) {
	tests := []struct {
		name string
		base []string
		mode domain.Mode
		want string
	}{
		{name: "defaults", base: []string{"--x"}, mode: domain.ModeAuto, want: "--x --allowedTools mcp__* --permission-mode acceptEdits"},
		{name: "bypass", base: nil, mode: domain.ModeBypass, want: "--allowedTools mcp__* --permission-mode bypassPermissions"},
		{name: "already present", base: []string{"--allowedTools", "Read", "--permission-mode", "plan"}, mode: domain.ModeAuto, want: "--allowedTools Read --permission-mode plan"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := strings.Join(acp.ClaudeCodeProfile{}.SpawnArgs(testCase.base, testCase.mode), " ")

			if got != testCase.want {
				t.Fatalf("SpawnArgs = %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 不可信內容只交給尊重權限閘門的後端
//
//	Scenario: 只有能每個工具都徵詢且尊重權限閘門的 profile 可處理不可信內容；目前只有 claude-code（go-inbox-advice: Untrusted turns need a backend that asks before every tool）
//	  Given 沒有 profile、claude-code、cursor、agy profile 的 ACP 後端
//	  When 檢查它是否可處理不可信內容
//	  Then 只有 claude-code 沒有錯誤；其餘回 ErrUngatedAgent
func Test_Backend_DeclaresPermissionGateEnforcement(t *testing.T) {
	tests := []struct {
		name    string
		profile acp.Profile
		refused bool
	}{
		{name: "no profile", profile: nil, refused: true},
		{name: "claude code", profile: acp.ClaudeCodeProfile{}},
		{name: "cursor cannot ask before every tool", profile: acp.CursorProfile{}, refused: true},
		{name: "agy cannot ask before every tool", profile: acp.AgyProfile{}, refused: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			backend := acp.NewBackend("agent", nil, testCase.profile)

			err := domain.RequireGated("agent", domain.Resolved{Backend: backend})

			if refused := errors.Is(err, domain.ErrUngatedAgent); refused != testCase.refused || (err != nil) != testCase.refused {
				t.Fatalf("err = %v, want refused = %v", err, testCase.refused)
			}
		})
	}
}

// Feature: ACP agent session
//
//	Scenario: model 與 effort 不放進啟動參數
//	  Given claude-code、agy profile 各自啟動的假 agent，OpenOptions 帶 model 與 effort
//	  When 開啟 session
//	  Then 行程的參數沒有 model 與 effort 的值
func Test_Backend_Open_KeepsModelAndEffortOutOfTheArguments(t *testing.T) {
	model, effort := "model-in-argv", "effort-in-argv"
	for name, profile := range map[string]acp.Profile{"claude code": acp.ClaudeCodeProfile{}, "agy": acp.AgyProfile{}} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(fakeAgentEnv, modeNormal)
			capturePath := filepath.Join(t.TempDir(), "capture.log")
			t.Setenv(fakeCaptureEnv, capturePath)
			backend := acp.NewBackend(os.Args[0], nil, profile)
			options := openOptions(&eventRecorder{}, &fixedGate{})
			options.Model, options.Effort = &model, &effort

			session, err := backend.Open(t.Context(), options)
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			t.Cleanup(func() { _ = session.Close(context.Background()) })

			argv, _, _ := strings.Cut(readCapture(t, capturePath), "\n")
			if !strings.HasPrefix(argv, "argv") || strings.Contains(argv, model) || strings.Contains(argv, effort) {
				t.Fatalf("argv = %q", argv)
			}
		})
	}
}

// Feature: ACP agent session
//
//	Scenario: 沒有登入的 Claude Provider 不啟動（claude-account-dir: A Claude Provider without a login does not start）
//	  Given 啟動前檢查回傳錯誤的 backend
//	  When 開啟 session
//	  Then 回傳該錯誤，沒有任何 agent 行程啟動；檢查通過時照常開啟
func Test_Backend_Open_StartCheck(t *testing.T) {
	t.Run("failing check starts no process", func(t *testing.T) {
		t.Setenv(fakeAgentEnv, modeNormal)
		capturePath := filepath.Join(t.TempDir(), "capture.log")
		t.Setenv(fakeCaptureEnv, capturePath)
		backend := acp.NewBackend(os.Args[0], nil, acp.ClaudeCodeProfile{}, acp.WithStartCheck(func() error { return errors.New("還沒登入") }))

		_, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{}))
		if err == nil || !strings.Contains(err.Error(), "還沒登入") {
			t.Fatalf("Open error = %v", err)
		}
		if _, statErr := os.Stat(capturePath); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("a process started: %v", statErr)
		}
	})
	t.Run("passing check opens the session", func(t *testing.T) {
		backend, _ := newBackend(t, modeNormal, acp.WithStartCheck(func() error { return nil }))
		session, err := backend.Open(t.Context(), openOptions(&eventRecorder{}, &fixedGate{}))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = session.Close(context.Background()) })
	})
}
