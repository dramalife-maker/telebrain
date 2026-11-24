package brain

import (
	"testing"
	"time"

	domain "telebrain/domain/agent"
)

func stringsEqual(got *string, want string) bool { return got != nil && *got == want }

// Feature: 佔位訊息狀態
//
//	Scenario: 事件切換相位文字（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 剛建立的狀態機
//	  When 收到思考事件、工具事件（含工具名稱）
//	  Then 先編輯為「思考中…」，再編輯為「執行工具中…」且不露出工具名稱（兩次編輯間隔足夠）
func Test_PlaceholderStatus_OnEvent_SwitchesPhase(t *testing.T) {
	start := time.Now()
	machine := newPlaceholderStatus(start)

	thinking := machine.onEvent(domain.Event{Kind: domain.EventThought}, start.Add(3*time.Second))
	tooling := machine.onEvent(domain.Event{Kind: domain.EventTool, ToolTitle: "mcp__telebrain__mytodo_add"}, start.Add(6*time.Second))

	if !stringsEqual(thinking, labelThinking) || !stringsEqual(tooling, labelTooling) {
		t.Fatalf("thinking=%v tooling=%v", thinking, tooling)
	}
}

// Feature: 佔位訊息狀態
//
//	Scenario: 沉默達門檻時升級提示（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 沒有活動的狀態機
//	  When 經過 15 秒、300 秒，之後又有工具事件
//	  Then 先顯示「仍在處理…」，再顯示「可能卡住…」，有新活動後回到「執行工具中…」
func Test_PlaceholderStatus_OnTick_EscalatesWhenIdle(t *testing.T) {
	start := time.Now()
	machine := newPlaceholderStatus(start)

	stillWorking := machine.onTick(start.Add(idleHint))
	stuck := machine.onTick(start.Add(stuckHint))
	resumed := machine.onEvent(domain.Event{Kind: domain.EventTool}, start.Add(stuckHint+3*time.Second))

	if !stringsEqual(stillWorking, labelStillWorking) || !stringsEqual(stuck, labelMaybeStuck) || !stringsEqual(resumed, labelTooling) {
		t.Fatalf("stillWorking=%v stuck=%v resumed=%v", stillWorking, stuck, resumed)
	}
}

// Feature: 佔位訊息狀態
//
//	Scenario: 編輯節流與補送（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 剛編輯過一次「思考中…」
//	  When 1 秒後來工具事件（被節流），之後文字事件在節流期滿時到達
//	  Then 工具事件不立即編輯；節流期滿後的文字事件補送「執行工具中…」；相同文字不重複編輯
func Test_PlaceholderStatus_Throttles_AndFlushesPending(t *testing.T) {
	start := time.Now()
	machine := newPlaceholderStatus(start)
	machine.onEvent(domain.Event{Kind: domain.EventThought}, start.Add(time.Second))

	throttled := machine.onEvent(domain.Event{Kind: domain.EventTool}, start.Add(2*time.Second))
	flushed := machine.onEvent(domain.Event{Kind: domain.EventText, Text: "字"}, start.Add(4*time.Second))
	repeated := machine.onEvent(domain.Event{Kind: domain.EventTool}, start.Add(8*time.Second))

	if throttled != nil || !stringsEqual(flushed, labelTooling) || repeated != nil {
		t.Fatalf("throttled=%v flushed=%v repeated=%v", throttled, flushed, repeated)
	}
}
