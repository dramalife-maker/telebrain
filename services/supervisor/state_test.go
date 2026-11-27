package supervisor

import "testing"

// Feature: 執行狀態
//
//	Scenario: 控制台服務的埠由目前的位址判斷：設定模式是設定頁的臨時埠，執行模式是 MCP 埠；其他埠與還沒有位址時都不是（go-console-apis: Console API parity）
//	  Given 剛建立的狀態、進入設定模式（位址 127.0.0.1:5001）、進入執行模式（埠 6002）
//	  When 問各個埠是不是服務的埠
//	  Then 剛建立時任何埠都不是；設定模式只有 5001；執行模式只有 6002
func Test_State_IsServedPort(t *testing.T) {
	state := NewState()
	before := state.IsServedPort(5001)
	state.enterSetup(setupCause{reason: "first run"}, "127.0.0.1:5001")
	setup, setupOther := state.IsServedPort(5001), state.IsServedPort(6002)
	state.enterRunning(6002, "token")
	running, runningOld := state.IsServedPort(6002), state.IsServedPort(5001)

	if before || !setup || setupOther || !running || runningOld {
		t.Fatalf("before %v, setup %v/%v, running %v/%v", before, setup, setupOther, running, runningOld)
	}
}
