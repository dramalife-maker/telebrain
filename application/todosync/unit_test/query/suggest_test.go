package query_test

import (
	"context"
	"errors"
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
}

func (fake *lister) Handle(_ context.Context, probe query.Probe) ([]todosync.RemoteTool, error) {
	fake.asked = append(fake.asked, probe)
	return fake.tools, fake.err
}

type suggester struct {
	answer  string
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
