package studio

import "testing"

// Feature: 工作室
//
//	Scenario: 工作室的狀態由執行中的 session 推出：沒有是閒置、有是工作中、有卡住的是卡住
//	  Given 不同的執行中 session 組合
//	  When 推狀態
//	  Then 如表
//
// spectra-scenario: studios / Status follows events
func Test_StateOf(t *testing.T) {
	cases := []struct {
		name    string
		running []Session
		want    State
	}{
		{"nothing runs", nil, StateIdle},
		{"a window waits", []Session{{Status: SessionIdle}}, StateWorking},
		{"a window and a worker run", []Session{{Status: SessionRunning}, {Status: SessionRunning}}, StateWorking},
		{"a worker is blocked", []Session{{Status: SessionRunning}, {Status: SessionBlocked}}, StateStuck},
		{"the blocked one comes first", []Session{{Status: SessionBlocked}, {Status: SessionRunning}}, StateStuck},
	}
	for _, testCase := range cases {
		if got := StateOf(testCase.running); got != testCase.want {
			t.Errorf("%s: StateOf = %q, want %q", testCase.name, got, testCase.want)
		}
	}
}
