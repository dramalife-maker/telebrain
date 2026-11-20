package contracttests

import (
	"strings"
	"testing"
)

// Feature: 控制台即時事件
//
//	Scenario: 串流以 hello 開始
//	  Given 運作中的實例
//	  When 訂閱 GET /api/events
//	  Then 回應是 text/event-stream，第一個事件是 hello
//
//	對應 openspec console-live-events: Server-sent change events
func Test_Events_Stream_StartsWithHello(t *testing.T) {
	verifies(t, "console-live-events", "Server-sent change events")
	ctx, inst := startInstance(t)

	stream := inst.Console.Subscribe(ctx, t)

	if stream.Status != 200 || !strings.HasPrefix(stream.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("status %d content-type %q", stream.Status, stream.Header.Get("Content-Type"))
	}
	if first := stream.NextName(t, eventTimeout); first != "hello" {
		t.Fatalf("first event %q, want hello", first)
	}
}

// Feature: 控制台即時事件
//
//	Scenario: MCP 建立待辦後收到 todos 事件
//	  Given 已訂閱 /api/events 並收到 hello
//	  When 透過 MCP 呼叫 mytodo_add
//	  Then 串流收到名為 todos 的事件
//
//	對應 openspec console-live-events: Server-sent change events、
//	Change detection for every writer
func Test_Events_Todos_EmittedAfterMCPAdd(t *testing.T) {
	verifies(t, "console-live-events", "Server-sent change events")
	verifies(t, "console-live-events", "Change detection for every writer")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)
	stream := inst.Console.Subscribe(ctx, t)
	if first := stream.NextName(t, eventTimeout); first != "hello" {
		t.Fatalf("first event %q, want hello", first)
	}

	inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "觸發事件"})

	stream.WaitName(t, "todos", eventTimeout)
}
