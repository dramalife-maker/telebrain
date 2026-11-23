package followup_test

import (
	"strings"
	"testing"
	"time"

	"telebrain/domain/followup"
)

// Feature: 交辦追蹤
//
//	Scenario: 一行文字帶出編號、狀態、下次 UTC 時間、間隔、次數、目的地、agent 與 prompt，列表模式把 prompt 截成 60 字，完成後附結果（go-heartbeat-followups: Followup parity）
//	  Given 一筆 active 的追蹤與一筆已完成、帶結果與 model 的追蹤
//	  When 組出一行文字
//	  Then 與 Rust 版相同的欄位順序；active 沒有狀態標記；done 標 [done] 並附 result；列表模式的長 prompt 以 … 結尾
func Test_Line(t *testing.T) {
	thread, model, summary := int64(7), "fast", "好了"
	next := time.Date(2026, 8, 1, 1, 10, 0, 0, time.UTC)
	active := followup.Followup{ID: 3, Title: "查 CI", Prompt: "看 pipeline", ChatID: -100, NextRun: next, IntervalSeconds: 300, AgentType: "fake", Status: followup.StatusActive}
	done := followup.Followup{ID: 4, Title: "查", Prompt: strings.Repeat("長", 70), ChatID: -100, ThreadID: &thread, NextRun: next, IntervalSeconds: 60, AttemptCount: 2, AgentType: "fake", AgentModel: &model, Status: followup.StatusDone, ResultSummary: &summary}

	if got, want := followup.Line(active, false), "#3 查 CI → 下次 2026-08-01 01:10:00 UTC · every 300s · attempt 0 · chat=-100 · agent=fake · prompt=看 pipeline"; got != want {
		t.Fatalf("active = %q, want %q", got, want)
	}
	listed := followup.Line(done, true)
	if want := "#4 [done] 查 → 下次 2026-08-01 01:10:00 UTC · every 60s · attempt 2 · chat=-100 thread=7 · agent=fake/fast · prompt=" + strings.Repeat("長", 60) + "… · result=好了"; listed != want {
		t.Fatalf("done = %q, want %q", listed, want)
	}
	if whole := followup.Line(done, false); !strings.Contains(whole, strings.Repeat("長", 70)) {
		t.Fatalf("untruncated = %q", whole)
	}
}

// Feature: 交辦追蹤
//
//	Scenario: 名稱清單以方括號與逗號列出（go-heartbeat-followups: Followup parity）
//	  Given 兩個 agent 名稱
//	  When 組成清單文字
//	  Then 與 Rust 版 {:?} 輸出相同
func Test_DebugList(t *testing.T) {
	if got := followup.DebugList([]string{"a", "b"}); got != `["a", "b"]` {
		t.Fatalf("list = %s", got)
	}
}
