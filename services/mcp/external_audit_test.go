package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"telebrain/domain/mcpclient"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Feature: 外部呼叫的稽核
//
//	Scenario: 每次呼叫記一列工具名稱與結果，不存參數與回傳；不在工具組的名稱記 denied（external-mcp-gateway: Calls are audited and old records purged）
//	  Given 可搜尋記憶與讀待辦的 client
//	  When 搜尋關鍵字 secret、讀不存在的待辦、呼叫 send_message、列工具
//	  Then 三列紀錄依序 ok、tool_error、denied；沒有任何欄位含 secret；tools/list 不記
//
// spectra-scenario: external-mcp-gateway / Call is recorded without arguments
func Test_External_RecordsEveryToolCallWithoutItsArguments(t *testing.T) {
	handler, client, database := newExternalAuditFixture(t)
	client.Tools = []string{"memory_search", "mytodo_get"}

	postExternal(t, handler, client, callRequest("memory_search", `{"keyword":"secret"}`))
	postExternal(t, handler, client, callRequest("mytodo_get", `{"todo_id":999}`))
	postExternal(t, handler, client, callRequest("send_message", `{"chat_id":"1","text":"secret"}`))
	postExternal(t, handler, client, listRequest)

	var rows []string
	err := database.WithContext(context.Background()).Raw(`SELECT client_id || '|' || tool_name || '|' || outcome || '|' || (duration_ms >= 0) || '|' || called_at FROM mcp_client_calls ORDER BY id`).Scan(&rows).Error
	stamp := "|1|2026-11-06 01:00:00+08:00"
	want := []string{"1|memory_search|ok" + stamp, "1|mytodo_get|tool_error" + stamp, "1|send_message|denied" + stamp}
	if err != nil || strings.Join(rows, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows %q, err %v", rows, err)
	}
}

// Feature: 外部呼叫的稽核
//
//	Scenario: JSON-RPC 錯誤記 protocol_error（external-mcp-gateway: Calls are audited and old records purged）
//	  Given 下一層對 tools/call 回錯誤
//	  When 經稽核呼叫可用的工具
//	  Then 錯誤原樣回傳，紀錄是 protocol_error
func Test_AuditCalls_RecordsAProtocolError(t *testing.T) {
	records := &callRecorder{}
	failure := errors.New("broken request")
	handle := auditCalls(records, mcpclient.Client{ID: 3}, func(string) bool { return true }, func() time.Time { return fixedNow })(
		func(context.Context, string, sdkmcp.Request) (sdkmcp.Result, error) { return nil, failure })

	_, err := handle(context.Background(), "tools/call", &sdkmcp.CallToolRequest{Params: &sdkmcp.CallToolParamsRaw{Name: strings.Repeat("長", 300)}})

	if !errors.Is(err, failure) || len(records.calls) != 1 || records.calls[0].Outcome != mcpclient.OutcomeProtocolError || records.calls[0].ClientID != 3 || len([]rune(records.calls[0].Tool)) != 100 {
		t.Fatalf("err %v, calls %+v", err, records.calls)
	}
}

type callRecorder struct {
	mcpclient.Repository
	calls []mcpclient.Call
}

func (recorder *callRecorder) RecordCall(_ context.Context, call mcpclient.Call) error {
	recorder.calls = append(recorder.calls, call)
	return nil
}
