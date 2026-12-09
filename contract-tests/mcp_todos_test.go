package contracttests

import (
	"fmt"
	"strings"
	"testing"
)

const cardRelayInstruction = "【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。"

// Feature: MCP 待辦工具確認卡
//
//	Scenario: 新增、更新、完成都回傳確認卡
//	  Given 運作中的實例與已初始化的 MCP 客戶端
//	  When 依序呼叫 mytodo_add、mytodo_update、mytodo_complete
//	  Then 每次回傳都以確認卡第一行起頭；新增的卡片結尾帶回覆指示
//
//	對應 openspec todo-reply-card: Todo tools return a confirmation card
func Test_MCPTodoTools_ReturnConfirmationCard_Sequence(t *testing.T) {
	verifies(t, "todo-reply-card", "Todo tools return a confirmation card")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	steps := []struct {
		name            string
		tool            string
		arguments       map[string]any
		wantPrefix      string
		wantRelaySuffix bool
	}{
		{
			name: "add", tool: "mytodo_add", arguments: map[string]any{"title": "買菜"},
			wantPrefix: "✅ 已新增待辦 T-1\n買菜\n狀態：未開始", wantRelaySuffix: true,
		},
		{
			name: "update", tool: "mytodo_update", arguments: map[string]any{"todo_id": 1, "title": "買好菜"},
			wantPrefix: "✏️ 已更新待辦 T-1\n買好菜\n狀態：未開始",
		},
		{
			name: "complete", tool: "mytodo_complete", arguments: map[string]any{"todo_id": 1},
			wantPrefix: "✔️ 已完成待辦 T-1\n買好菜\n狀態：已完成",
		},
	}
	for _, step := range steps {
		card := inst.CallTool(ctx, t, client, step.tool, step.arguments)
		if !strings.HasPrefix(card, step.wantPrefix) {
			t.Fatalf("%s card:\n%s", step.name, card)
		}
		if step.wantRelaySuffix && !strings.HasSuffix(card, cardRelayInstruction) {
			t.Fatalf("%s card lacks the relay instruction:\n%s", step.name, card)
		}
	}
}

// Feature: MCP 待辦工具確認卡
//
//	Scenario: 不存在的待辦回傳錯誤而非確認卡
//	  Given 沒有任何待辦的實例
//	  When 呼叫 mytodo_complete 帶不存在的 todo_id
//	  Then 回傳以「錯誤」起頭的訊息
//
//	對應 openspec todo-reply-card: Todo tools return a confirmation card
func Test_MCPTodoTools_ReportError_MissingTodo(t *testing.T) {
	verifies(t, "todo-reply-card", "Todo tools return a confirmation card")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	message := inst.CallTool(ctx, t, client, "mytodo_complete", map[string]any{"todo_id": 424242})

	if !strings.HasPrefix(message, "錯誤") {
		t.Fatalf("expected an error message, got:\n%s", message)
	}
}

// Feature: MCP 待辦工具
//
//	Scenario: MCP 建立的待辦出現在控制台
//	  Given 運作中的實例
//	  When 以 chat_id 呼叫 mytodo_add
//	  Then GET /api/todos 含該待辦，source_type 為 chat
//
//	對應 openspec todo-record: Todo source；daily-planning: Todo list API
func Test_MCPTodoTools_Add_AppearsInConsole(t *testing.T) {
	verifies(t, "todo-record", "Todo source")
	verifies(t, "daily-planning", "Todo list API")
	ctx, inst := startInstance(t)
	client := inst.NewMCPClient(ctx, t)

	card := inst.CallTool(ctx, t, client, "mytodo_add", map[string]any{"title": "從 MCP 新增", "chat_id": fmt.Sprint(inst.ChatID)})

	if !strings.HasPrefix(card, "✅ 已新增待辦 T-") {
		t.Fatalf("card:\n%s", card)
	}
	todo := findActiveTodo(ctx, t, inst, 1)
	if todo == nil || todo["title"] != "從 MCP 新增" || todo["source_type"] != "chat" {
		t.Fatalf("console todo: %v", todo)
	}
}
