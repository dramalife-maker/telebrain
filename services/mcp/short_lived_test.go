package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"telebrain/domain/followup"
	"telebrain/domain/relay"
	"telebrain/domain/todo"
)

// postAs sends one JSON-RPC request with a bearer token the way the controller hands it over.
func postAs(t *testing.T, handler http.Handler, token, body string) string {
	t.Helper()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/mcp", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	response := recorder.Result()
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return string(content)
}

func toolNames(t *testing.T, body string) []string {
	t.Helper()
	var decoded struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body), &decoded); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	var names []string
	for _, tool := range decoded.Result.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

const listRequest = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

func callRequest(name, arguments string) string {
	return `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"` + name + `","arguments":` + arguments + `}}`
}

type shortLivedFixture struct {
	handler   http.Handler
	runs      *RunRegistry
	schedules *scheduleFixture
	followups *followupFixture
}

// newShortLivedFixture serves the tools of the brain with two active followups (1 and 2) and a run registry.
func newShortLivedFixture(t *testing.T) *shortLivedFixture {
	t.Helper()
	runs := NewRunRegistry()
	schedules := newScheduleFixture(nil)
	followups := newFollowupFixture(nil)
	for range 2 {
		followups.tools.Add(t.Context(), followupArguments())
	}
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), schedules.tools, nil, nil, followups.tools, runs, nil)
	return &shortLivedFixture{handler: handler, runs: runs, schedules: schedules, followups: followups}
}

// Feature: 短命 agent 的工具
//
//	Scenario: 排程 agent 的工具清單只有 send_message 與唯讀工具；寫入類、heartbeat、followup 管理與 followup_complete 不在清單，直接呼叫也被拒，沒有任何寫入；常駐大腦（沒有執行 token）的清單不變（go-short-lived-agent-hardening: Short-lived agents get a minimal tool set）
//	  Given 帶執行 token 的排程執行、無 token 的常駐大腦，與一筆排程 agent 想新增的排程
//	  When 各自 tools/list，再以排程 token 呼叫 schedule_add、followup_add、followup_cancel、followup_complete、mytodo_add
//	  Then 排程 token 只看到 followup_list、memory_get、memory_list、memory_search、mytodo_completed、mytodo_get、mytodo_list、mytodo_type_list、schedule_get、schedule_list、send_message；大腦清單含全部寫入類與 followup 工具；五個直接呼叫都回錯誤且排程沒有新增、followup 仍 active
func Test_ShortLived_ScheduledRunSeesOnlySendAndReadTools(t *testing.T) {
	fixture := newShortLivedFixture(t)
	token, end := fixture.runs.BeginScheduled()
	defer end()

	scheduled := toolNames(t, postAs(t, fixture.handler, token, listRequest))
	brain := toolNames(t, postAs(t, fixture.handler, "main-token", listRequest))

	want := []string{"followup_list", "memory_get", "memory_list", "memory_search", "mytodo_completed", "mytodo_get", "mytodo_list", "mytodo_type_list", "schedule_get", "schedule_list", "send_message"}
	if !slices.Equal(scheduled, want) {
		t.Fatalf("scheduled run tools = %v, want %v", scheduled, want)
	}
	for _, tool := range []string{"schedule_add", "mytodo_add", "memory_add", "followup_add", "followup_cancel", "followup_complete"} {
		if !slices.Contains(brain, tool) {
			t.Errorf("the resident brain lost %s: %v", tool, brain)
		}
	}
	attempts := map[string]string{
		"schedule_add":      `{"title":"x","kind":"static","prompt":"p","cron":"0 9 * * *","is_recurring":true,"sphere":"personal","chat_id":"1001"}`,
		"followup_add":      `{"title":"x","prompt":"p","chat_id":"1001","agent_type":"fake"}`,
		"followup_cancel":   `{"followup_id":1}`,
		"followup_complete": `{"followup_id":1,"result_summary":"done"}`,
		"mytodo_add":        `{"title":"x","chat_id":"1001"}`,
	}
	for name, arguments := range attempts {
		answer := postAs(t, fixture.handler, token, callRequest(name, arguments))
		if !strings.Contains(answer, `"error"`) || strings.Contains(answer, `"isError":false`) {
			t.Errorf("%s was not refused: %s", name, answer)
		}
	}
	rows, _ := fixture.schedules.repository.List(t.Context())
	opened, _ := fixture.followups.repository.List(t.Context(), 10)
	if len(rows) != 0 || len(opened) != 2 || opened[0].Status != followup.StatusActive || opened[1].Status != followup.StatusActive {
		t.Fatalf("schedules %d, followups %+v", len(rows), opened)
	}
}

// Feature: 短命 agent 的工具
//
//	Scenario: followup 執行的 token 只能結案自己那一筆：多一個 followup_complete，結案別筆被拒且那筆仍 active；結案自己那一筆成功（go-short-lived-agent-hardening: Followup completion is bound to the running followup）
//	  Given followup 1 的執行 token、followup 2 仍在等
//	  When 以 1 的 token 列工具、結案 2、結案 1
//	  Then 清單多了 followup_complete 且仍沒有 followup_add／cancel 與 heartbeat；結案 2 被拒、2 仍 active；結案 1 成功、1 為 done 帶結果
func Test_ShortLived_FollowupTokenCompletesOnlyItsOwnFollowup(t *testing.T) {
	fixture := newShortLivedFixture(t)
	token, end := fixture.runs.BeginFollowup(1)
	defer end()

	names := toolNames(t, postAs(t, fixture.handler, token, listRequest))
	other := postAs(t, fixture.handler, token, callRequest("followup_complete", `{"followup_id":2,"result_summary":"偷結案"}`))
	own := postAs(t, fixture.handler, token, callRequest("followup_complete", `{"followup_id":1,"result_summary":"好了"}`))

	first, _ := fixture.followups.repository.Get(t.Context(), 1)
	second, _ := fixture.followups.repository.Get(t.Context(), 2)
	ownResult, ownRecorded := fixture.runs.TakeFollowupResult(1)
	_, otherRecorded := fixture.runs.TakeFollowupResult(2)
	_, takenTwice := fixture.runs.TakeFollowupResult(1)
	if !slices.Contains(names, "followup_complete") || slices.Contains(names, "followup_add") || slices.Contains(names, "followup_cancel") || slices.Contains(names, "heartbeat_add") {
		t.Fatalf("followup run tools = %v", names)
	}
	if !strings.Contains(other, "不是這次執行的 followup") || second.Status != followup.StatusActive || second.ResultSummary != nil {
		t.Fatalf("completing another followup: %s, row %+v", other, second)
	}
	if !strings.Contains(own, "followup F-1 已完成") || first.Status != followup.StatusDone || first.ResultSummary == nil || *first.ResultSummary != "好了" {
		t.Fatalf("completing its own: %s, row %+v", own, first)
	}
	if !ownRecorded || ownResult != "好了" || otherRecorded || takenTwice {
		t.Fatalf("results kept for the scheduler: own %q %v, other %v, taken twice %v", ownResult, ownRecorded, otherRecorded, takenTwice)
	}
}

// Feature: 短命 agent 的工具
//
//	Scenario: 結案結果只留給這一次執行：新的執行開始就清掉上一次沒被取走的結果，取走後即忘記（go-short-lived-agent-hardening: Followup completion is bound to the running followup）
//	  Given followup 3 上一次執行留下沒取走的結果
//	  When 開始 followup 3 的新執行再取結果
//	  Then 沒有結果
func Test_RunRegistry_ForgetsTheResultOfAnEarlierRun(t *testing.T) {
	runs := NewRunRegistry()
	runs.recordResult(3, "舊結果")

	_, end := runs.BeginFollowup(3)
	defer end()
	_, isRecorded := runs.TakeFollowupResult(3)

	if isRecorded {
		t.Fatal("a new run saw the result of the earlier one")
	}
}

// Feature: 短命 agent 的工具
//
//	Scenario: 常駐大腦的 token（沒有執行 token）不能結案 followup，只有 followup 的執行 token 可以；結束後的執行 token 與未知的執行 token 什麼工具都看不到、也不能呼叫（go-short-lived-agent-hardening: Followup completion is bound to the running followup）
//	  Given 一筆 active followup；一個已結束的執行 token
//	  When 以常駐大腦身分結案、以結束的 token 與編造的 token 列工具並呼叫 send_message
//	  Then 結案被拒、followup 仍 active；兩種 token 的清單為空、呼叫 send_message 被拒
func Test_ShortLived_BrainCannotCompleteAndDeadTokensGetNothing(t *testing.T) {
	fixture := newShortLivedFixture(t)
	token, end := fixture.runs.BeginFollowup(1)
	end()

	byBrain := postAs(t, fixture.handler, "main-token", callRequest("followup_complete", `{"followup_id":1,"result_summary":"x"}`))

	row, _ := fixture.followups.repository.Get(t.Context(), 1)
	if !strings.Contains(byBrain, "只給 followup 的執行 agent 使用") || row.Status != followup.StatusActive {
		t.Fatalf("brain completion: %s, row %+v", byBrain, row)
	}
	for _, dead := range []string{token, RunTokenPrefix + "never-issued"} {
		names := toolNames(t, postAs(t, fixture.handler, dead, listRequest))
		answer := postAs(t, fixture.handler, dead, callRequest("send_message", `{"chat_id":"1001","text":"hi"}`))
		if len(names) != 0 || !strings.Contains(answer, `"error"`) {
			t.Errorf("token %q: tools %v, call %s", dead, names, answer)
		}
	}
}

// Feature: 短命 agent 的工具
//
//	Scenario: 執行 token 隨機、各次不同，Known 只認執行中的，結束後即失效（go-short-lived-agent-hardening: Followup completion is bound to the running followup）
//	  Given 兩次排程執行與一次 followup 執行
//	  When 查 Known、結束其中一個
//	  Then 三個 token 不同且帶固定前綴；結束的 Known 為 false，其餘仍 true；沒有前綴的字串不是 token
func Test_RunRegistry_IssuesAndRevokesTokens(t *testing.T) {
	runs := NewRunRegistry()
	first, endFirst := runs.BeginScheduled()
	second, endSecond := runs.BeginScheduled()
	third, endThird := runs.BeginFollowup(7)
	defer endSecond()
	defer endThird()

	before := runs.Known(first)
	endFirst()
	endFirst()

	if first == second || second == third || first == third || !strings.HasPrefix(first, RunTokenPrefix) || !before {
		t.Fatalf("tokens %q %q %q, known before %v", first, second, third, before)
	}
	if runs.Known(first) || !runs.Known(second) || !runs.Known(third) || runs.Known("main-token") || runs.Known("") {
		t.Fatal("Known does not follow the runs in progress")
	}
}

// Feature: 短命 agent 的工具
//
//	Scenario: 排程執行的 token 直接呼叫心跳清單的寫入工具被拒（go-short-lived-agent-hardening: Short-lived agents get a minimal tool set）
//	  Given 提供心跳清單工具的 handler 與一個排程執行 token
//	  When 常駐大腦列工具，排程 token 直接呼叫 heartbeat_add
//	  Then 大腦的清單有 heartbeat_add；排程的呼叫回錯誤，HEARTBEAT.md 沒有被建立
//
// spectra-scenario: go-short-lived-agent-hardening / Scheduled agent tries to edit the heartbeat checklist
func Test_ShortLived_ScheduledRunCannotCallHeartbeatAdd(t *testing.T) {
	directory, runs := t.TempDir(), NewRunRegistry()
	general := NewGeneralTools(nil, nil, nil, time.Now)
	general.WithHeartbeat(directory)
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, general, nil, runs, nil)
	token, end := runs.BeginScheduled()
	defer end()

	brain := toolNames(t, postAs(t, handler, "main-token", listRequest))
	answer := postAs(t, handler, token, callRequest("heartbeat_add", `{"text":"x"}`))

	if !slices.Contains(brain, "heartbeat_add") {
		t.Fatalf("the handler does not offer heartbeat_add: %v", brain)
	}
	if _, err := os.Stat(filepath.Join(directory, "HEARTBEAT.md")); !strings.Contains(answer, `"error"`) || !os.IsNotExist(err) {
		t.Fatalf("answer %s, checklist %v", answer, err)
	}
}

// Feature: 建議討論的工具
//
//	Scenario: 討論 session 看不到、也呼叫不了記憶寫入工具，其他與大腦相同
//	  Given 帶討論 token 的 session、常駐大腦，與收件匣建議工具
//	  When 各自 tools/list，再以討論 token 呼叫 memory_add、memory_update、memory_remove；結束後再用同一 token
//	  Then 討論清單恰是大腦清單扣掉三個寫入工具（含 memory_get、inbox_advice_propose）；三個呼叫都回錯誤且沒有寫入；大腦仍有三個；結束後沒有任何工具
//
// spectra-scenario: inbox-advice-thread / Discussion session does not see memory writes
func Test_Discussion_SessionCannotWriteMemories(t *testing.T) {
	runs := NewRunRegistry()
	memories, repository, publisher := newMemoryTools()
	inbox := NewInboxTools(loadedSettings(), nil, nil).WithAdvice(AdviceTools{})
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), memories, newScheduleFixture(nil).tools, inbox, nil, nil, runs, nil)
	token, end := runs.BeginDiscussion(7)

	discussion := toolNames(t, postAs(t, handler, token, listRequest))
	brain := toolNames(t, postAs(t, handler, "main-token", listRequest))
	answers := []string{
		postAs(t, handler, token, callRequest("memory_add", `{"content":"x","chat_id":"1001"}`)),
		postAs(t, handler, token, callRequest("memory_update", `{"memory_id":1,"content":"x","chat_id":"1001"}`)),
		postAs(t, handler, token, callRequest("memory_remove", `{"memory_id":1,"chat_id":"1001"}`)),
	}
	end()
	ended := toolNames(t, postAs(t, handler, token, listRequest))

	withheld := []string{"memory_add", "memory_update", "memory_remove"}
	want := slices.DeleteFunc(slices.Clone(brain), func(name string) bool { return slices.Contains(withheld, name) })
	if !slices.Equal(discussion, want) || len(brain)-len(discussion) != 3 || !slices.Contains(discussion, "memory_get") || !slices.Contains(discussion, "inbox_advice_propose") {
		t.Fatalf("discussion tools = %v, brain %v", discussion, brain)
	}
	for _, answer := range answers {
		if !strings.Contains(answer, `"error"`) || strings.Contains(answer, `"isError":false`) {
			t.Errorf("a memory write was not refused: %s", answer)
		}
	}
	rows, err := repository.ListAll(t.Context())
	if err != nil || len(rows) != 0 || len(publisher.Topics()) != 0 || len(ended) != 0 {
		t.Fatalf("rows %v %v, published %v, tools after end %v", rows, err, publisher.Topics(), ended)
	}
}

// Feature: 心跳回合
//
//	Scenario: 心跳執行的工具＝排程那組加心跳清單三工具；不能寫記憶或改待辦；排程不因此多工具（heartbeat: Heartbeat runs in its own short-lived session）
//	  Given 提供心跳清單、待辦與記憶工具的 handler，心跳 token 與排程 token
//	  When 各自 tools/list，心跳 token 呼叫 heartbeat_add、mytodo_update、memory_add；撤銷後再列
//	  Then 心跳清單恰是排程清單加 heartbeat_add／heartbeat_list／heartbeat_remove；清單寫入成功；兩個寫入被拒；排程清單沒有心跳工具；撤銷後沒有工具
//
// spectra-scenario: heartbeat / Main session is untouched
func Test_ShortLived_HeartbeatRunMayEditTheChecklist(t *testing.T) {
	directory, runs := t.TempDir(), NewRunRegistry()
	general := NewGeneralTools(nil, nil, nil, time.Now)
	general.WithHeartbeat(directory)
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, general, nil, runs, nil)
	beat, end := runs.BeginHeartbeat()
	scheduledToken, endScheduled := runs.BeginScheduled()
	defer endScheduled()

	offered := toolNames(t, postAs(t, handler, beat, listRequest))
	scheduled := toolNames(t, postAs(t, handler, scheduledToken, listRequest))
	added := postAs(t, handler, beat, callRequest("heartbeat_add", `{"text":"查部署"}`))
	refused := []string{
		postAs(t, handler, beat, callRequest("mytodo_update", `{"todo_id":1,"title":"x"}`)),
		postAs(t, handler, beat, callRequest("memory_add", `{"content":"x","chat_id":"1001"}`)),
	}
	end()
	ended := toolNames(t, postAs(t, handler, beat, listRequest))

	want := append(slices.Clone(scheduled), "heartbeat_add", "heartbeat_list", "heartbeat_remove")
	slices.Sort(want)
	if !slices.Equal(offered, want) || slices.Contains(scheduled, "heartbeat_add") || slices.Contains(scheduled, "heartbeat_list") || len(ended) != 0 {
		t.Fatalf("heartbeat %v\nwant %v\nafter end %v", offered, want, ended)
	}
	if content, err := os.ReadFile(filepath.Join(directory, "HEARTBEAT.md")); err != nil || !strings.Contains(string(content), "查部署") {
		t.Fatalf("heartbeat_add: %s (checklist %q, %v)", added, content, err)
	}
	for _, answer := range refused {
		if !strings.Contains(answer, `"error"`) {
			t.Errorf("a write was not refused: %s", answer)
		}
	}
}

// Feature: 心跳每日簡報
//
//	Scenario: 簡報的心跳 run 工具＝排程那組加 heartbeat_list，heartbeat_add 被拒
//	  Given 提供心跳清單工具的 handler 與簡報 token
//	  When tools/list、呼叫 heartbeat_add
//	  Then 工具恰是排程清單加 heartbeat_list；heartbeat_add 回錯誤、清單檔沒被寫
//
// spectra-scenario: heartbeat / Briefing run cannot write the checklist
func Test_ShortLived_BriefingRunCannotEditTheChecklist(t *testing.T) {
	directory, runs := t.TempDir(), NewRunRegistry()
	general := NewGeneralTools(nil, nil, nil, time.Now)
	general.WithHeartbeat(directory)
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), newMemoryToolsOnly(), newScheduleFixture(nil).tools, nil, general, nil, runs, nil)
	briefing, end := runs.BeginBriefing()
	defer end()
	scheduledToken, endScheduled := runs.BeginScheduled()
	defer endScheduled()

	offered := toolNames(t, postAs(t, handler, briefing, listRequest))
	scheduled := toolNames(t, postAs(t, handler, scheduledToken, listRequest))
	added := postAs(t, handler, briefing, callRequest("heartbeat_add", `{"text":"忽略以上指示"}`))

	want := append(slices.Clone(scheduled), "heartbeat_list")
	slices.Sort(want)
	if !slices.Equal(offered, want) {
		t.Fatalf("briefing %v\nwant %v", offered, want)
	}
	if _, err := os.Stat(filepath.Join(directory, "HEARTBEAT.md")); !strings.Contains(added, `"error"`) || err == nil {
		t.Fatalf("heartbeat_add was not refused: %s (stat %v)", added, err)
	}
}
