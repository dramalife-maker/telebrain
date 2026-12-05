package acp

import (
	"encoding/json"
	"slices"
	"testing"

	domain "telebrain/domain/agent"
)

// Feature: ACP session/update 的解碼
//
//	Scenario: tool_call 不論 content 形狀都發出工具事件；message chunk 只在 content 是文字物件時發出文字
//	  Given claude-agent-acp 0.112.0 的 Read tool_call（content 是陣列）與各種 content 形狀的更新
//	  When 收到通知
//	  Then 工具事件帶 kind 與 title；文字物件出文字；讀不懂的 message content 沒有事件
func Test_Session_HandleNotification_ContentShapes_Table(t *testing.T) {
	const readCall = `"_meta":{"claudeCode":{"toolName":"Read"}},"toolCallId":"toolu_1","sessionUpdate":"tool_call","name":"Read","rawInput":{},"status":"pending","title":"Read File","kind":"read","locations":[]`
	readEvent := []domain.Event{{Kind: domain.EventTool, ToolKind: "read", ToolTitle: "Read File"}}
	tests := []struct {
		name   string
		update string
		want   []domain.Event
	}{
		{name: "read call of claude-agent-acp", update: `{` + readCall + `,"content":[]}`, want: readEvent},
		{name: "tool call with content blocks", update: `{` + readCall + `,"content":[{"type":"content","content":{"type":"text","text":"a"}}]}`, want: readEvent},
		{name: "tool call with a content object", update: `{` + readCall + `,"content":{"type":"text","text":"a"}}`, want: readEvent},
		{name: "tool call without content", update: `{` + readCall + `}`, want: readEvent},
		{name: "message chunk", update: `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"回覆"}}`, want: []domain.Event{{Kind: domain.EventText, Text: "回覆"}}},
		{name: "message chunk of an image", update: `{"sessionUpdate":"agent_message_chunk","content":{"type":"image","data":"x"}}`},
		{name: "message chunk with an array", update: `{"sessionUpdate":"agent_message_chunk","content":[{"type":"text","text":"a"}]}`},
		{name: "message chunk with a string", update: `{"sessionUpdate":"agent_message_chunk","content":"a"}`},
		{name: "message chunk with wrong field types", update: `{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":1}}`},
		{name: "message chunk without content", update: `{"sessionUpdate":"agent_message_chunk"}`},
		{name: "message chunk with null", update: `{"sessionUpdate":"agent_message_chunk","content":null}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var events []domain.Event
			active := &session{options: domain.OpenOptions{OnEvent: func(event domain.Event) { events = append(events, event) }}}

			active.handleNotification(methodUpdate, json.RawMessage(`{"sessionId":"s","update":`+testCase.update+`}`))

			if !slices.Equal(events, testCase.want) {
				t.Fatalf("events = %+v, want %+v", events, testCase.want)
			}
		})
	}
}
