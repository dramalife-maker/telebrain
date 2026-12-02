package query_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"telebrain/application/todosync/query"
	"telebrain/domain/todosync"
)

type lister struct {
	tools []todosync.RemoteTool
	err   error
	asked []query.Probe

	// result and callErr answer Call; holdCall makes Call wait for ctx.
	result   todosync.ToolResult
	callErr  error
	holdCall bool
	called   []string
	args     []map[string]any
}

func (fake *lister) Handle(_ context.Context, probe query.Probe) ([]todosync.RemoteTool, error) {
	fake.asked = append(fake.asked, probe)
	return fake.tools, fake.err
}

func (fake *lister) Call(ctx context.Context, _ query.Probe, tool string, args map[string]any) (todosync.ToolResult, error) {
	fake.called = append(fake.called, tool)
	fake.args = append(fake.args, args)
	if fake.holdCall {
		<-ctx.Done()
		return todosync.ToolResult{}, ctx.Err()
	}
	return fake.result, fake.callErr
}

// suggester answers the first prompt with answer and the n-th later prompt with then[n-1]; the n-th later prompt fails
// with thenErr when it is set.
type suggester struct {
	answer  string
	then    []string
	thenErr error
	err     error
	hold    bool
	prompts []string
}

func (fake *suggester) Suggest(ctx context.Context, prompt string) (string, error) {
	fake.prompts = append(fake.prompts, prompt)
	if fake.hold {
		<-ctx.Done()
		return "", ctx.Err()
	}
	if later := len(fake.prompts) - 1; later > 0 {
		if fake.thenErr != nil {
			return "", fake.thenErr
		}
		if later <= len(fake.then) {
			return fake.then[later-1], nil
		}
	}
	return fake.answer, fake.err
}

const good = `{"create_tool":"create_task","create_args":{"name":"{{title}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[],"notes":""}`

func tools() []todosync.RemoteTool {
	return []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{"type": "object"}}, {Name: "update_task", InputSchema: map[string]any{"type": "object"}}}
}

// Feature: 連接器建議
//
//	Scenario: 建議先列出伺服器的工具、把清單交給 agent 分析、驗證後回傳；不呼叫任何工具（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 帶 token 的探測與回答合法建議的 agent
//	  When 建議
//	  Then 探測原樣交給工具清單；agent 的提示含工具名稱與 UNTRUSTED_TOOL_LIST；結果是 create_task 的建議
func Test_SuggestConnector_ReturnsAValidatedSuggestion(t *testing.T) {
	token := "secret-abcd"
	source, agent := &lister{tools: tools()}, &suggester{answer: "結果 " + good}

	suggestion, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp", Token: &token})

	if err != nil || suggestion.CreateTool != "create_task" || len(source.asked) != 1 || source.asked[0].URL != "http://x/mcp" || *source.asked[0].Token != token {
		t.Fatalf("suggestion %+v, err %v, asked %+v", suggestion, err, source.asked)
	}
	if len(agent.prompts) != 1 || !strings.Contains(agent.prompts[0], `"name":"create_task"`) || !strings.Contains(agent.prompts[0], "<UNTRUSTED_TOOL_LIST>") {
		t.Fatalf("prompt = %v", agent.prompts)
	}
}

// Feature: 連接器建議
//
//	Scenario: 工具清單讀不到時錯誤原樣回傳、不問 agent；分析失敗、逾時與驗證失敗都是 AnalysisError，訊息不帶 token（go-draft-suggest-kiro: Schedule draft and connector suggestion parity）
//	  Given 讀不到工具的伺服器；agent 失敗且錯誤文字含 token；agent 太慢；agent 建議清單外的工具；建議模板用了沒定義的欄位
//	  When 建議
//	  Then 第一個回探測的錯誤且 agent 沒被問；第二個的訊息不含 token；第三個 TimedOut 且訊息為「分析逾時」；第四個訊息為「建議的工具不在清單內：delete_everything」；第五個是驗證錯誤
func Test_SuggestConnector_Failures(t *testing.T) {
	token := "secret-abcd"
	probe := query.Probe{URL: "http://x/mcp", Token: &token}

	unreachable := errors.New("unreachable")
	closed := &suggester{answer: good}
	_, probeErr := query.NewSuggestConnector(&lister{err: unreachable}, closed).Handle(t.Context(), probe)

	_, failed := query.NewSuggestConnector(&lister{tools: tools()}, &suggester{err: errors.New("auth failed for secret-abcd")}).Handle(t.Context(), probe)
	_, slow := query.NewSuggestConnector(&lister{tools: tools()}, &suggester{hold: true}).WithTimeout(20*time.Millisecond).Handle(t.Context(), probe)
	_, unknown := query.NewSuggestConnector(&lister{tools: tools()}, &suggester{answer: strings.Replace(good, "create_task", "delete_everything", 1)}).Handle(t.Context(), probe)
	_, undefined := query.NewSuggestConnector(&lister{tools: tools()}, &suggester{answer: strings.Replace(good, "{{title}}", "{{titel}}", 1)}).Handle(t.Context(), probe)

	var analysis *query.AnalysisError
	if !errors.Is(probeErr, unreachable) || len(closed.prompts) != 0 {
		t.Fatalf("probe error %v, agent asked %d times", probeErr, len(closed.prompts))
	}
	if !errors.As(failed, &analysis) || strings.Contains(analysis.Message, token) || analysis.TimedOut {
		t.Fatalf("failed = %v", failed)
	}
	if !errors.As(slow, &analysis) || !analysis.TimedOut || analysis.Message != "分析逾時" {
		t.Fatalf("slow = %v", slow)
	}
	if !errors.As(unknown, &analysis) || analysis.Message != "建議的工具不在清單內：delete_everything" {
		t.Fatalf("unknown = %v", unknown)
	}
	if !errors.As(undefined, &analysis) || !strings.Contains(analysis.Message, "titel") {
		t.Fatalf("undefined = %v", undefined)
	}
}

const sampledSuggestion = `{"create_tool":"create_task","create_args":{"name":"{{title}}","project":"{{param.project}}"},"update_tool":null,"update_args":null,"id_path":"id","status_map":{"open":null,"doing":null,"done":null,"cancelled":null},"params":[{"name":"project","label":"專案","description":"","required":false,"default":null,"options_source":{"tool":"%s","args":{"archived":false},"list_path":"projects","value_path":"id","label_path":"name"}}],"notes":""}`

const pickedPaths = `{"list_path":"result.items","value_path":"key","label_path":"title"}`

func sampledTools(sourceTool string, annotated ...func(*todosync.RemoteTool)) []todosync.RemoteTool {
	source := todosync.RemoteTool{Name: sourceTool, InputSchema: map[string]any{"type": "object"}}
	for _, annotate := range annotated {
		annotate(&source)
	}
	return []todosync.RemoteTool{{Name: "create_task", InputSchema: map[string]any{"type": "object"}}, source}
}

func itemsResult() todosync.ToolResult {
	return todosync.ToolResult{Structured: map[string]any{"result": map[string]any{
		"items": []any{map[string]any{"key": "MIR", "title": "MIR 專案"}},
	}}}
}

// Feature: 建議試抓選項
//
//	Scenario: 路徑由實際回傳決定
//	  Given 唯讀的 list_projects 回傳 result.items 的清單，agent 第一次猜 list_path 為 projects
//	  When 建議，agent 看了結構後挑 result.items、key、title
//	  Then project 參數的 list_path 是 result.items，選項是 MIR／MIR 專案，工具以建議的參數只呼叫一次
//
// spectra-scenario: todo-connector-params / Paths come from the real result
func Test_SuggestConnector_TakesThePathsFromTheRealResult(t *testing.T) {
	source := &lister{tools: sampledTools("list_projects"), result: itemsResult()}
	agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "list_projects"), then: []string{pickedPaths}}

	suggestion, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp"})

	if err != nil || len(suggestion.Params) != 1 {
		t.Fatalf("suggestion %+v, err %v", suggestion, err)
	}
	got := suggestion.Params[0].OptionsSource
	if got.ListPath != "result.items" || got.ValuePath != "key" || got.LabelPath != "title" {
		t.Fatalf("source %+v", got)
	}
	sampled := suggestion.Sampled["project"]
	if sampled.Note != "" || len(sampled.Options) != 1 || sampled.Options[0] != (todosync.Option{Value: "MIR", Label: "MIR 專案"}) {
		t.Fatalf("sampled %+v", sampled)
	}
	if len(source.called) != 1 || source.called[0] != "list_projects" || source.args[0]["archived"] != false {
		t.Fatalf("called %v with %v", source.called, source.args)
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 送給 agent 的結構沒有值
//	  Given 同上的回傳
//	  When 要 agent 挑路徑
//	  Then 提示含 result.items、key、title，不含 MIR 專案
//
// spectra-scenario: todo-connector-params / Shape carries no values
func Test_SuggestConnector_SendsTheAgentOnlyTheShape(t *testing.T) {
	source := &lister{tools: sampledTools("list_projects"), result: itemsResult()}
	agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "list_projects"), then: []string{pickedPaths}}

	if _, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp"}); err != nil {
		t.Fatal(err)
	}

	if len(agent.prompts) != 2 {
		t.Fatalf("%d prompts", len(agent.prompts))
	}
	second := agent.prompts[1]
	for _, want := range []string{"result.items", "key", "title"} {
		if !strings.Contains(second, want) {
			t.Errorf("prompt lacks %q:\n%s", want, second)
		}
	}
	for _, value := range []string{"MIR", "MIR 專案"} {
		if strings.Contains(second, value) {
			t.Errorf("prompt holds the value %q:\n%s", value, second)
		}
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 可能寫入的工具不呼叫
//	  Given 建議的選項來源 sync_projects 沒有標註
//	  When 建議
//	  Then sync_projects 沒被呼叫，也沒有第二次問 agent；選項來源保留原路徑，options_note 為「工具未標示唯讀，未試抓」；建議仍成功
//
// spectra-scenario: todo-connector-params / Tool that may write is not called
func Test_SuggestConnector_DoesNotCallAToolThatMayWrite(t *testing.T) {
	cases := map[string][]func(*todosync.RemoteTool){
		"no annotations":   nil,
		"destructive hint": {func(tool *todosync.RemoteTool) { tool.DestructiveHint = new(true) }},
	}
	for name, annotate := range cases {
		source := &lister{tools: sampledTools("sync_projects", annotate...), result: itemsResult()}
		agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "sync_projects"), then: []string{pickedPaths}}

		suggestion, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp"})

		if err != nil || len(source.called) != 0 || len(agent.prompts) != 1 {
			t.Fatalf("%s: err %v, called %v, %d prompts", name, err, source.called, len(agent.prompts))
		}
		if suggestion.Sampled["project"].Note != "工具未標示唯讀，未試抓" || suggestion.Params[0].OptionsSource.ListPath != "projects" {
			t.Fatalf("%s: suggestion %+v", name, suggestion)
		}
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 工具標示唯讀就可以呼叫，不論名稱
//	  Given 名稱為 sync_projects 但 readOnlyHint 為真
//	  When 建議
//	  Then 工具被呼叫一次且選項被採用
func Test_SuggestConnector_CallsAToolAnnotatedReadOnly(t *testing.T) {
	source := &lister{tools: sampledTools("sync_projects", func(tool *todosync.RemoteTool) { tool.ReadOnlyHint = true }), result: itemsResult()}
	agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "sync_projects"), then: []string{pickedPaths}}

	suggestion, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp"})

	if err != nil || len(source.called) != 1 || len(suggestion.Sampled["project"].Options) != 1 {
		t.Fatalf("err %v, called %v, suggestion %+v", err, source.called, suggestion)
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 試抓失敗時建議仍成功、保留原路徑並說明原因，原因不帶 token
//	  Given 呼叫失敗（錯誤文字含 token）、工具回傳錯誤、回傳不是 JSON、agent 失敗、agent 答非所問、挑的路徑解析不出清單
//	  When 建議
//	  Then 每一種都回傳建議，list_path 仍是 projects、沒有 options，options_note 有內容且不含 token
func Test_SuggestConnector_KeepsTheFirstPathsWhenSamplingFails(t *testing.T) {
	token := "secret-abcd"
	cases := []struct {
		name   string
		source *lister
		agent  *suggester
		note   string
	}{
		{"call fails", &lister{callErr: errors.New("boom secret-abcd")}, &suggester{then: []string{pickedPaths}}, "boom"},
		{"tool reports an error", &lister{result: todosync.ToolResult{IsError: true, Text: "denied"}}, &suggester{then: []string{pickedPaths}}, "denied"},
		{"result is not JSON", &lister{result: todosync.ToolResult{Text: "plain", Content: "plain"}}, &suggester{then: []string{pickedPaths}}, "不是 JSON"},
		{"agent fails", &lister{result: itemsResult()}, &suggester{thenErr: errors.New("agent down secret-abcd")}, "agent down"},
		{"agent answers nonsense", &lister{result: itemsResult()}, &suggester{then: []string{"不知道"}}, "分析輸出不符合格式"},
		{"picked paths do not parse", &lister{result: itemsResult()}, &suggester{then: []string{`{"list_path":"result.items","value_path":"nope","label_path":"title"}`}}, "第 1 筆選項的值是空的或找不到"},
		{"picked list is empty", &lister{result: todosync.ToolResult{Structured: map[string]any{"result": map[string]any{"items": []any{}}}}}, &suggester{then: []string{pickedPaths}}, "空"},
	}
	for _, c := range cases {
		c.source.tools = sampledTools("list_projects")
		c.agent.answer = fmt.Sprintf(sampledSuggestion, "list_projects")

		suggestion, err := query.NewSuggestConnector(c.source, c.agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp", Token: &token})

		note := suggestion.Sampled["project"].Note
		if err != nil || len(suggestion.Params) != 1 || suggestion.Params[0].OptionsSource.ListPath != "projects" {
			t.Fatalf("%s: err %v, suggestion %+v", c.name, err, suggestion)
		}
		if !strings.Contains(note, c.note) || strings.Contains(note, token) || suggestion.Sampled["project"].Options != nil {
			t.Fatalf("%s: sampled %+v", c.name, suggestion.Sampled["project"])
		}
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 整個建議（含試抓）不超過既有逾時，逾時時建議仍成功
//	  Given 工具呼叫一直不回
//	  When 建議，逾時 50 毫秒
//	  Then 在逾時後不久回傳建議，沒有選項、有 options_note
func Test_SuggestConnector_SamplingStaysWithinTheSuggestionTimeout(t *testing.T) {
	source := &lister{tools: sampledTools("list_projects"), holdCall: true}
	agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "list_projects"), then: []string{pickedPaths}}

	started := time.Now()
	suggestion, err := query.NewSuggestConnector(source, agent).WithTimeout(50*time.Millisecond).Handle(t.Context(), query.Probe{URL: "http://x/mcp"})

	if err != nil || suggestion.Sampled["project"].Note == "" || suggestion.Sampled["project"].Options != nil || suggestion.Params[0].OptionsSource.ListPath != "projects" {
		t.Fatalf("err %v, suggestion %+v", err, suggestion)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("took %v", elapsed)
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 沒有選項來源的參數不試抓
//	  Given 建議沒有 options_source
//	  When 建議
//	  Then 沒有呼叫工具，也沒有第二次問 agent，Sampled 為空
func Test_SuggestConnector_SamplesNothingWithoutAnOptionsSource(t *testing.T) {
	source := &lister{tools: tools()}
	agent := &suggester{answer: good}

	suggestion, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp"})

	if err != nil || len(source.called) != 0 || len(agent.prompts) != 1 || len(suggestion.Sampled) != 0 {
		t.Fatalf("err %v, called %v, %d prompts, sampled %v", err, source.called, len(agent.prompts), suggestion.Sampled)
	}
}

// Feature: 建議試抓選項
//
//	Scenario: 試抓失敗寫 WARN 日誌，日誌不含 token 與外部服務回傳的內容
//	  Given 工具回傳錯誤，錯誤文字含 token 與機密內容；另一個情境是呼叫失敗
//	  When 建議
//	  Then 日誌有 WARN、參數與工具名稱，沒有 token 也沒有機密內容
func Test_SuggestConnector_SamplingFailureIsLoggedWithoutTheTokenOrTheResult(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	token := "secret-abcd"

	for _, source := range []*lister{
		{result: todosync.ToolResult{IsError: true, Text: "機密內容 secret-abcd"}},
		{callErr: errors.New("connect refused secret-abcd")},
	} {
		source.tools = sampledTools("list_projects")
		agent := &suggester{answer: fmt.Sprintf(sampledSuggestion, "list_projects")}
		if _, err := query.NewSuggestConnector(source, agent).Handle(t.Context(), query.Probe{URL: "http://x/mcp", Token: &token}); err != nil {
			t.Fatal(err)
		}
	}

	text := logs.String()
	if strings.Count(text, "level=WARN") != 2 || !strings.Contains(text, "param=project") || !strings.Contains(text, "tool=list_projects") {
		t.Fatalf("logs:\n%s", text)
	}
	if strings.Contains(text, token) || strings.Contains(text, "機密內容") {
		t.Fatalf("logs leak:\n%s", text)
	}
}
