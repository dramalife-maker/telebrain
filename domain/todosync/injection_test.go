package todosync_test

import (
	"testing"

	"telebrain/domain/todosync"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 外部同步 prompt 擋得住偽造的標記
//
//	Scenario: 遠端 MCP server 的工具清單、工具結果的鍵名與模型建議的參數都放進 Payload，組出來的建議 prompt 沒有可被當真的偽造標記
//	  Given 工具名稱、說明、輸入 schema、結果的鍵名，以及參數名稱、標籤、選項來源工具都是 untrustedtest.Payload
//	  When 組出建議連接器設定的 prompt 與找選項路徑的 prompt
//	  Then 沒有偽造的標籤，真區塊裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
func Test_SuggestPrompts_KeepForgedMarkersOut(t *testing.T) {
	payload := untrustedtest.Payload
	tools := []todosync.RemoteTool{{Name: payload, Description: &payload, InputSchema: map[string]any{payload: payload}}}
	untrustedtest.AssertNoForgery(t, "BuildSuggestPrompt", todosync.BuildSuggestPrompt(tools))
	shape := todosync.ResultShape(todosync.ToolResult{Structured: map[string]any{payload: []any{map[string]any{payload: payload}}}})
	if shape == "" {
		t.Fatal("empty shape")
	}
	param := todosync.Param{Name: payload, Label: payload}
	untrustedtest.AssertNoForgery(t, "BuildOptionsPathsPrompt", todosync.BuildOptionsPathsPrompt(param, payload, shape))
}
