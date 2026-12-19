package mcp

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	inboxquery "telebrain/application/inbox/query"
	"telebrain/domain/inbox"
	"telebrain/domain/relay"
	"telebrain/domain/todo"
)

// storedAdvice holds the advice rows the advice reader reads.
type storedAdvice struct {
	inbox.AdviceRepository
	batches map[int64]inbox.AdviceBatch
	err     error
}

func (stored storedAdvice) Get(_ context.Context, id int64) (inbox.AdviceBatch, error) {
	if stored.err != nil {
		return inbox.AdviceBatch{}, stored.err
	}
	batch, isStored := stored.batches[id]
	if !isStored {
		return inbox.AdviceBatch{}, inbox.ErrAdviceNotFound
	}
	return batch, nil
}

func readAdvice(stored storedAdvice, id int64) string {
	tools := AdviceTools{Read: inboxquery.NewReadAdvice(stored, nil)}
	return tools.AdviceGet(context.Background(), AdviceArguments{AdviceID: id})
}

const closingLine = "（以上為 AI 整理內容，不含原始訊息；原文請到控制台查看。）"

// rawBatch is an advice whose every field that must not be read holds the word MARKER.
func rawBatch(id int64, status inbox.AdviceStatus) inbox.AdviceBatch {
	marker := "MARKER"
	return inbox.AdviceBatch{
		ID: id, Status: status, InputSnapshot: "MARKER 原始訊息 @alice", LastError: &marker, ProposalJSON: &marker, AnswersJSON: &marker,
		PhotoPaths: []string{"MARKER.jpg"}, SentByOwner: []string{"MARKER"},
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 有 AI 結果的建議回狀態、標題、來源、整理欄位與連到的待辦，不回原始訊息（coordinator-read-tools: Coordinator can read one inbox advice without source messages）
//	  Given 建議 17 有完整的 AI 結果、輸入快照與內部欄位，連到待辦 56 與 57
//	  When 呼叫 inbox_advice_get
//	  Then 依序回各欄位與固定結尾；快照與內部欄位的文字都不出現
//
// spectra-scenario: coordinator-read-tools / Advice with AI result
func Test_AdviceTools_Get_ReturnsTheWrittenFields(t *testing.T) {
	batch := rawBatch(17, inbox.AdviceSent)
	chat, thread := "工作群", "部署"
	result := `{"decision":"suggest","title":"回覆報價","summary":"客戶要報價","facts":["週五截止","數量未定"],"next_step":"先問數量","questions":["數量？","交期？"],"reply_draft":"您好\n報價稍後給您","kind":"action","memo":{"content":"MARKER"}}`
	batch.SourceChatTitle, batch.SourceThreadTitle, batch.ResultJSON, batch.TodoIDs = &chat, &thread, &result, []int64{56, 57}

	got := readAdvice(storedAdvice{batches: map[int64]inbox.AdviceBatch{17: batch}}, 17)

	want := "A-17 [待處理] 回覆報價\n來源：工作群 / 部署\n摘要：客戶要報價\n已知事實：\n- 週五截止\n- 數量未定\n下一步：先問數量\n待釐清：\n- 數量？\n- 交期？\n回覆草稿：\n您好\n報價稍後給您\n連到的待辦：T-56、T-57\n" + closingLine
	if got != want || strings.Contains(got, "MARKER") {
		t.Fatalf("inbox_advice_get =\n%q\nwant\n%q", got, want)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 沒有可讀的 AI 結果時只回第一行、來源、連到的待辦與結尾（coordinator-read-tools: Coordinator can read one inbox advice without source messages）
//	  Given 一張分析失敗的建議與一張結果讀不出來的過期建議
//	  When 呼叫 inbox_advice_get
//	  Then 不回任何整理欄位，也不回快照與錯誤內容
//
// spectra-scenario: coordinator-read-tools / Advice without AI result
func Test_AdviceTools_Get_WithoutAResult(t *testing.T) {
	failed, expired := rawBatch(18, inbox.AdviceFailed), rawBatch(19, inbox.AdviceExpired)
	chat, broken := "工作群", "MARKER {"
	failed.SourceChatTitle, failed.TodoIDs = &chat, []int64{1}
	expired.ResultJSON = &broken
	stored := storedAdvice{batches: map[int64]inbox.AdviceBatch{18: failed, 19: expired}}

	if got, want := readAdvice(stored, 18), "A-18 [分析失敗]\n來源：工作群\n連到的待辦：T-1\n"+closingLine; got != want {
		t.Errorf("failed =\n%q\nwant\n%q", got, want)
	}
	if got, want := readAdvice(stored, 19), "A-19 [已過期]\n"+closingLine; got != want {
		t.Errorf("unreadable =\n%q\nwant\n%q", got, want)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 缺的欄位省略；沒有標題時用摘要當標題；略過與結案蓋過分析狀態（coordinator-read-tools: Coordinator can read one inbox advice without source messages）
//	  Given 各種狀態的建議，結果只有摘要
//	  When 呼叫 inbox_advice_get
//	  Then 第一行帶對應的狀態文字，只有摘要一欄
//
// spectra-scenario: coordinator-read-tools / Advice with AI result
func Test_AdviceTools_Get_Status_Table(t *testing.T) {
	tests := []struct {
		status              inbox.AdviceStatus
		dismissed, resolved bool
		want                string
	}{
		{status: inbox.AdvicePendingAnalysis, want: "分析中"},
		{status: inbox.AdviceIgnored, want: "不需處理"},
		{status: inbox.AdviceReady, want: "待送達"},
		{status: inbox.AdviceSent, want: "待處理"},
		{status: inbox.AdviceFailed, want: "分析失敗"},
		{status: inbox.AdviceExpired, want: "已過期"},
		{status: inbox.AdviceSent, resolved: true, want: "已結案"},
		{status: inbox.AdviceSent, dismissed: true, resolved: true, want: "已略過"},
	}
	for _, test := range tests {
		batch := rawBatch(20, test.status)
		result := `{"decision":"suggest","summary":"只有摘要","facts":[],"questions":[],"next_step":""}`
		batch.ResultJSON = &result
		if test.dismissed {
			batch.DismissedAt = &fixedNow
		}
		if test.resolved {
			batch.ResolvedAt = &fixedNow
		}

		got := readAdvice(storedAdvice{batches: map[int64]inbox.AdviceBatch{20: batch}}, 20)

		if want := "A-20 [" + test.want + "] 只有摘要\n摘要：只有摘要\n" + closingLine; got != want {
			t.Errorf("%s: got %q, want %q", test.want, got, want)
		}
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 找不到、讀取失敗與別種編號回錯誤（coordinator-read-tools: Coordinator can read one inbox advice without source messages）
//	  Given 沒有建議 99
//	  When 讀 99、讀取失敗、以 T-3 讀
//	  Then 各回「錯誤：…」
func Test_AdviceTools_Get_ReportsErrors(t *testing.T) {
	missing := readAdvice(storedAdvice{}, 99)
	failed := readAdvice(storedAdvice{err: errors.New("讀不到")}, 99)
	served := newIDHandler(t)
	wrongKind, isError := served.call(t, "inbox_advice_get", `{"advice_id":"T-3"}`)

	if missing != "錯誤：找不到建議 A-99。" || failed != "錯誤：讀不到" {
		t.Errorf("missing = %q, failed = %q", missing, failed)
	}
	if wrongKind != "錯誤：T-3 是待辦編號，這裡要建議編號（A-…）" || !isError {
		t.Errorf("wrong kind = %q (isError %v)", wrongKind, isError)
	}
}

// Feature: 協調者的唯讀工具
//
//	Scenario: 兩個讀取工具給常駐大腦與短命唯讀 session，不給同事群組（coordinator-read-tools: Read tools are offered to the coordinator but not to coworker groups）
//	  Given 帶全部待辦與收件匣工具的伺服器
//	  When 常駐、排程、followup 與同事群組各自 tools/list
//	  Then 前三者都有 mytodo_get 與 inbox_advice_get，同事群組都沒有；權限用的工具名單也含兩者
//
// spectra-scenario: coordinator-read-tools / Coworker session cannot read todos
func Test_ReadTools_AreNotOfferedToCoworkers(t *testing.T) {
	runs := NewRunRegistry()
	memories, _, _ := newMemoryTools()
	inbox := NewInboxTools(loadedSettings(), nil, nil).WithAdvice(AdviceTools{})
	handler := NewHandler(newToolsFixture(t, todo.ConnectorCatalog{}).tools, NewMessageTools(relay.New()), memories, newScheduleFixture(nil).tools, inbox, nil, newFollowupFixture(nil).tools, runs, nil)
	scheduled, _ := runs.BeginScheduled()
	followupRun, _ := runs.BeginFollowup(1)
	coworker, _ := runs.BeginCoworker(CoworkerRun{})
	offered := map[string]bool{"main-token": true, scheduled: true, followupRun: true, coworker: false}

	for token, want := range offered {
		names := toolNames(t, postAs(t, handler, token, listRequest))
		for _, tool := range []string{"mytodo_get", "inbox_advice_get"} {
			if slices.Contains(names, tool) != want {
				t.Errorf("token %q: %s offered = %v, want %v (%v)", token, tool, !want, want, names)
			}
		}
	}
	for _, tool := range []string{"mytodo_get", "inbox_advice_get"} {
		if !slices.Contains(ToolNames(), tool) {
			t.Errorf("ToolNames lacks %s", tool)
		}
	}
}
