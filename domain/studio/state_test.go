package studio

import "testing"

// Feature: 工作室清單顯示每個工作室在做什麼
//
//	Scenario: 狀態由工作室是否暫停與 worker 的 session 推出；PM 不算；件數是有 worker 在跑的任務數
//	  Given 不同的工作室狀態與未結束的 session 組合
//	  When 推狀態與件數
//	  Then 如表
//
// spectra-scenario: studios / Open PM alone is idle
// spectra-scenario: studios / Running worker pulses
// spectra-scenario: studios / Paused studio is yellow
// spectra-scenario: studios / Status follows events
func Test_StateOf(t *testing.T) {
	first, second := int64(1), int64(2)
	pm := func(status SessionStatus) Session { return Session{Role: RolePM, Status: status} }
	worker := func(task *int64, status SessionStatus) Session {
		return Session{Role: RoleWorker, TaskID: task, Status: status}
	}
	cases := []struct {
		name  string
		given Status
		open  []Session
		want  State
		tasks int
	}{
		{"nothing is open", StatusActive, nil, StateIdle, 0},
		{"the PM alone waits", StatusActive, []Session{pm(SessionIdle)}, StateIdle, 0},
		{"the PM alone answers", StatusActive, []Session{pm(SessionRunning)}, StateIdle, 0},
		{"the PM alone is blocked", StatusActive, []Session{pm(SessionBlocked)}, StateIdle, 0},
		{"a worker waits between turns", StatusActive, []Session{pm(SessionIdle), worker(&first, SessionIdle)}, StateIdle, 0},
		{"a worker runs", StatusActive, []Session{pm(SessionIdle), worker(&first, SessionRunning)}, StateWorking, 1},
		{"a sub-worker runs while its worker waits", StatusActive, []Session{worker(&first, SessionIdle), worker(&first, SessionRunning)}, StateWorking, 1},
		{"a worker and its sub-worker are one task", StatusActive, []Session{worker(&first, SessionRunning), worker(&first, SessionRunning), worker(&second, SessionRunning)}, StateWorking, 2},
		{"a worker is blocked", StatusActive, []Session{worker(&first, SessionRunning), worker(&second, SessionBlocked)}, StateStuck, 1},
		{"the blocked one comes first", StatusActive, []Session{worker(&first, SessionBlocked), worker(&second, SessionRunning)}, StateStuck, 1},
		{"paused with nothing open", StatusPaused, nil, StatePaused, 0},
		{"paused over a blocked and a running worker", StatusPaused, []Session{worker(&first, SessionBlocked), worker(&second, SessionRunning)}, StatePaused, 1},
	}
	for _, testCase := range cases {
		if got := StateOf(testCase.given, testCase.open); got != testCase.want {
			t.Errorf("%s: StateOf = %q, want %q", testCase.name, got, testCase.want)
		}
		if got := RunningTasks(testCase.open); got != testCase.tasks {
			t.Errorf("%s: RunningTasks = %d, want %d", testCase.name, got, testCase.tasks)
		}
	}
}
