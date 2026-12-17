package codex_test

import (
	"strings"
	"sync"
	"testing"

	domain "telebrain/domain/agent"
)

type eventLog struct {
	mutex  sync.Mutex
	events []domain.Event
}

func (log *eventLog) record(event domain.Event) {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	log.events = append(log.events, event)
}

func (log *eventLog) list() []domain.Event {
	log.mutex.Lock()
	defer log.mutex.Unlock()
	return append([]domain.Event(nil), log.events...)
}

// runTurn plays script as the only turn and returns the events, the stop reason and the prompt error.
func runTurn(t *testing.T, script string) ([]domain.Event, domain.Finished, error) {
	t.Helper()
	h := newHarness(t, map[int]string{1: script})
	log := &eventLog{}
	session, err := h.backend.Open(t.Context(), domain.OpenOptions{Cwd: t.TempDir(), OnEvent: log.record})
	if err != nil {
		t.Fatal(err)
	}
	finished, promptErr := session.Prompt(t.Context(), "hi")
	return log.list(), finished, promptErr
}

// Feature: AI 用量日誌
//
//	Scenario: turn.completed 帶用量時回合結果帶 token 數；沒帶時沒有用量（ai-run-log: Every AI turn writes one usage log line）
//	  Given 一個回合回報 input 8、cached 3、output 2，另一個回合不回報
//	  When 讀完回合
//	  Then 前者的 Usage 是 input 8、output 2、cache read 3 而沒有 cache write，並標明 input 含快取；後者 Usage 是 nil
func Test_Prompt_CarriesTheReportedUsage(t *testing.T) {
	_, reported, reportedErr := runTurn(t, `{"type":"thread.started","thread_id":"T1"}
{"type":"turn.completed","usage":{"input_tokens":8,"cached_input_tokens":3,"output_tokens":2}}
`)
	_, plain, plainErr := runTurn(t, `{"type":"thread.started","thread_id":"T1"}
{"type":"turn.completed"}
`)

	usage := reported.Usage
	if reportedErr != nil || plainErr != nil || usage == nil || plain.Usage != nil {
		t.Fatalf("reported %+v (%v), plain %+v (%v)", usage, reportedErr, plain.Usage, plainErr)
	}
	if *usage.InputTokens != 8 || *usage.OutputTokens != 2 || *usage.CacheReadTokens != 3 || usage.CacheWriteTokens != nil || !usage.InputIncludesCache {
		t.Fatalf("usage = %+v", usage)
	}
}

// Feature: codex 事件轉換
//
//	Scenario: 訊息與工具的序列（go-codex-headless: Codex events become agent events）
//	  Given 輸出含 thread.started、agent_message「checking」、mcp_tool_call 開始與完成、agent_message「done」、turn.completed
//	  When 讀完這一回合
//	  Then 事件依序為文字「checking」、一個工具事件、文字「\n\ndone」，回合以 end_turn 結束
func Test_Prompt_MessageAndToolSequence(t *testing.T) {
	script := `{"type":"thread.started","thread_id":"T1"}
{"type":"item.completed","item":{"id":"i0","type":"agent_message","text":"checking"}}
{"type":"item.started","item":{"id":"i1","type":"mcp_tool_call","server":"telebrain","tool":"send_message","status":"in_progress"}}
{"type":"item.completed","item":{"id":"i1","type":"mcp_tool_call","server":"telebrain","tool":"send_message","status":"completed"}}
{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"done"}}
{"type":"turn.completed","usage":{"input_tokens":8,"output_tokens":2}}
`

	events, finished, err := runTurn(t, script)

	if err != nil || finished.StopReason != "end_turn" || len(events) != 3 {
		t.Fatalf("events = %+v finished = %+v err = %v", events, finished, err)
	}
	if events[0].Kind != domain.EventText || events[0].Text != "checking" {
		t.Fatalf("first event = %+v", events[0])
	}
	if events[1].Kind != domain.EventTool || events[1].ToolKind != "other" || events[1].ToolTitle != "mcp__telebrain__send_message" {
		t.Fatalf("tool event = %+v", events[1])
	}
	if events[2].Kind != domain.EventText || events[2].Text != "\n\ndone" {
		t.Fatalf("last event = %+v", events[2])
	}
}

// Feature: codex 事件轉換
//
//	Scenario: 思考與各種工具 item（go-codex-headless: Codex events become agent events）
//	  Given 輸出含 reasoning、command_execution、file_change、web_search 與 turn.completed
//	  When 讀完這一回合
//	  Then 依序得到一個思考事件與三個工具事件（每個 item 只送一次，即使有 started 與 completed）
func Test_Prompt_ReasoningAndToolItems(t *testing.T) {
	script := `{"type":"thread.started","thread_id":"T1"}
{"type":"item.started","item":{"id":"r1","type":"reasoning"}}
{"type":"item.completed","item":{"id":"r1","type":"reasoning","text":"plan"}}
{"type":"item.started","item":{"id":"c1","type":"command_execution","command":"go test","status":"in_progress"}}
{"type":"item.completed","item":{"id":"c1","type":"command_execution","command":"go test","status":"completed","exit_code":0}}
{"type":"item.completed","item":{"id":"f1","type":"file_change","changes":[{"path":"a.go","kind":"update"}],"status":"completed"}}
{"type":"item.started","item":{"id":"w1","type":"web_search","query":"golang"}}
{"type":"turn.completed"}
`

	events, _, err := runTurn(t, script)

	if err != nil || len(events) != 4 || events[0].Kind != domain.EventThought {
		t.Fatalf("events = %+v err = %v", events, err)
	}
	for _, event := range events[1:] {
		if event.Kind != domain.EventTool || event.ToolTitle == "" {
			t.Fatalf("tool event = %+v", event)
		}
	}
	if events[1].ToolKind != "execute" || events[1].ToolTitle != "go test" || !strings.Contains(events[2].ToolTitle, "a.go") || !strings.Contains(events[3].ToolTitle, "golang") {
		t.Fatalf("tool events = %+v", events[1:])
	}
}

// Feature: codex 事件轉換
//
//	Scenario: 未知事件與未知 item 被忽略（go-codex-headless: Codex events become agent events）
//	  Given 輸出含 turn.started、type 為 future_item 的 item、無法解析的一行與 turn.completed
//	  When 讀完這一回合
//	  Then 沒有任何事件，回合仍正常完成
func Test_Prompt_UnknownEventsAreIgnored(t *testing.T) {
	script := `{"type":"thread.started","thread_id":"T1"}
{"type":"turn.started"}
not json at all
{"type":"item.completed","item":{"id":"x","type":"future_item","text":"?"}}
{"type":"turn.completed"}
`

	events, finished, err := runTurn(t, script)

	if err != nil || len(events) != 0 || finished.StopReason != "end_turn" {
		t.Fatalf("events = %+v finished = %+v err = %v", events, finished, err)
	}
}

// Feature: codex 失敗回報
//
//	Scenario: turn.failed 回傳含 codex 訊息的錯誤（go-codex-headless: Codex failures are reported to the caller）
//	  Given 輸出以 turn.failed 結束，訊息為 quota exceeded
//	  When 讀完這一回合
//	  Then prompt 回傳含 quota exceeded 的錯誤
func Test_Prompt_TurnFailed_ReportsCodexMessage(t *testing.T) {
	script := `{"type":"thread.started","thread_id":"T1"}
{"type":"turn.failed","error":{"message":"quota exceeded"}}
#exit 1
`

	_, _, err := runTurn(t, script)

	if err == nil || !strings.Contains(err.Error(), "quota exceeded") {
		t.Fatalf("err = %v", err)
	}
}

// Feature: codex 失敗回報
//
//	Scenario: 沒有 turn.completed 就結束（go-codex-headless: Codex failures are reported to the caller）
//	  Given 結束碼 0 但只印了 thread.started，以及結束碼 2、標準錯誤含 boom 與 stdin 提示
//	  When 讀完這一回合
//	  Then 前者的錯誤文字是固定句子；後者含 boom 且不含 stdin 提示
func Test_Prompt_EndsWithoutCompletion_Table(t *testing.T) {
	tests := []struct {
		name     string
		script   string
		contains string
		excludes string
		exact    string
	}{
		{name: "clean exit", script: "{\"type\":\"thread.started\",\"thread_id\":\"T1\"}\n", exact: "codex stream ended without turn.completed"},
		{name: "stderr text", script: "#stderr boom\n#stderr Reading additional input from stdin...\n#exit 2\n", contains: "boom", excludes: "Reading additional input"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, _, err := runTurn(t, testCase.script)

			if err == nil {
				t.Fatal("expected an error")
			}
			if testCase.exact != "" && err.Error() != testCase.exact {
				t.Fatalf("err = %q, want %q", err, testCase.exact)
			}
			if testCase.contains != "" && !strings.Contains(err.Error(), testCase.contains) || testCase.excludes != "" && strings.Contains(err.Error(), testCase.excludes) {
				t.Fatalf("err = %q", err)
			}
		})
	}
}

// Feature: codex 失敗回報
//
//	Scenario: 非致命的 error item 不中斷回合（go-codex-headless: Codex failures are reported to the caller）
//	  Given 輸出含 error item、agent_message 與 turn.completed
//	  When 讀完這一回合
//	  Then 回合完成且訊息被送出
func Test_Prompt_NonFatalErrorItem_DoesNotFailTurn(t *testing.T) {
	script := `{"type":"thread.started","thread_id":"T1"}
{"type":"item.completed","item":{"id":"e1","type":"error","message":"model metadata missing"}}
{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":"still fine"}}
{"type":"turn.completed"}
`

	events, finished, err := runTurn(t, script)

	if err != nil || finished.StopReason != "end_turn" || len(events) != 1 || events[0].Text != "still fine" {
		t.Fatalf("events = %+v finished = %+v err = %v", events, finished, err)
	}
}
