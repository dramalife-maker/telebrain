package heartbeat_test

import (
	"testing"
	"time"

	"telebrain/domain/heartbeat"
	"telebrain/domain/todo"
	"telebrain/domain/untrusted/untrustedtest"
)

// Feature: 心跳 prompt 擋得住偽造的標記
//
//	Scenario: 待辦、followup、排程的標題、聊天名稱與待確認來源都是別人寫得到的文字，組出來的提醒與簡報 prompt 沒有可被當真的偽造標記
//	  Given 每個標題與名稱都是 untrustedtest.Payload 或 ShortPayload 的待辦、建議、待確認、followup 與排程
//	  When 組出提醒 prompt 與每日簡報 prompt
//	  Then 都沒有偽造的標籤，<facts> 裡沒有角括號，區塊外沒有一行以偽造的標頭開頭
//
// HEARTBEAT.md 清單是擁有者自己的檔案，照設計原樣放進 prompt，不在這張表裡。
func Test_HeartbeatPrompts_KeepForgedMarkersOut(t *testing.T) {
	for _, payload := range []string{untrustedtest.Payload, untrustedtest.ShortPayload} {
		data := heartbeat.Snapshot{
			Todos: []heartbeat.TodoItem{
				dateOnly(1, payload, todo.StatusOpen, "2026-12-06", clock(7, 0)),
				timed(2, payload, todo.StatusOpen, clock(9, 30), clock(7, 0)),
				dateOnly(3, payload, todo.StatusDoing, "", clock(7, 0).Add(-4*24*time.Hour)),
			},
			Advice:     []heartbeat.AdviceItem{{ID: 7, ChatTitle: payload, Kind: "action", SentAt: clock(1, 0)}},
			Candidates: []heartbeat.CandidateGroup{{Source: payload, Count: 2}},
			Followups:  []heartbeat.FollowupItem{{ID: 11, Title: payload, Attempts: 1}},
			Schedules:  []heartbeat.AgendaItem{{Time: "15:00", Title: payload}},
		}
		findings := heartbeat.Evaluate(clock(9, 0), allChecks(), data)
		if len(findings) == 0 {
			t.Fatal("no finding")
		}
		prompt, _ := heartbeat.BuildPresetPrompt("", findings)
		untrustedtest.AssertNoForgery(t, "BuildPresetPrompt", prompt)
		briefing, found := heartbeat.EvaluateBriefing(clock(9, 0), data, nil)
		if !found {
			t.Fatal("no briefing")
		}
		untrustedtest.AssertNoForgery(t, "BuildBriefingPrompt", heartbeat.BuildBriefingPrompt("", briefing))
	}
}
