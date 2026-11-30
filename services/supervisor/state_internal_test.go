package supervisor

import "testing"

// Feature: 啟動完成
//
//	Scenario: 每次換模式都重新算啟動完成（setup-wizard: Setup wizard steps and resume）
//	  Given 已啟動完成的執行模式
//	  When 退回設定模式；再次啟動完成後重新進入執行模式
//	  Then 兩種情況都回報啟動未完成
func Test_State_StartupCompleteEndsWithTheMode(t *testing.T) {
	state := NewState()
	state.enterRunning(8765, "token")
	state.completeStartup()
	completed := state.Snapshot().StartupComplete

	state.enterSetup(setupCause{reason: "the port is taken"}, "127.0.0.1:1")
	inSetup := state.Snapshot().StartupComplete
	state.enterRunning(8765, "token")
	state.completeStartup()
	state.enterRunning(8765, "token")
	restarting := state.Snapshot().StartupComplete

	if !completed || inSetup || restarting {
		t.Fatalf("completed %v, in setup %v, restarting %v", completed, inSetup, restarting)
	}
}
