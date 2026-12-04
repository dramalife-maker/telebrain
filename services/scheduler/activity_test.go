package scheduler_test

import (
	"testing"

	"telebrain/domain/agent"
	"telebrain/domain/followup"
)

// Feature: 排程器是否正在跑 agent
//
//	Scenario: agent 排程執行中算排程、追蹤事項執行中算追蹤事項，跑完都不算（desktop-self-update: Restart refused while work is running）
//	  Given 一筆到期的 agent 排程與一筆到期的追蹤事項
//	  When tick，在各自的回合裡問一次，結束後再問
//	  Then 排程回合中只有排程、追蹤回合中只有追蹤事項、結束後都沒有
func Test_Activity_TellsTheRunningKind(t *testing.T) {
	f := newFixture(t)
	type running struct{ schedule, followup bool }
	var during []running
	f.backend.script = func(*fakeSession, string) (agent.Finished, error) {
		schedule, followup := f.activity.Running()
		during = append(during, running{schedule, followup})
		return agent.Finished{StopReason: "end_turn"}, nil
	}
	f.putAgentSchedule()
	f.putFollowup(followup.Followup{})

	f.scheduler().Tick(t.Context())
	afterSchedule, afterFollowup := f.activity.Running()

	if len(during) != 2 || during[0] != (running{schedule: true}) || during[1] != (running{followup: true}) || afterSchedule || afterFollowup {
		t.Fatalf("during %+v, after %v %v", during, afterSchedule, afterFollowup)
	}
}
