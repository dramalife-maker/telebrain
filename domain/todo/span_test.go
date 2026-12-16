package todo

import (
	"testing"
	"time"
)

// Feature: 待辦在行事曆上的期間
//
//	Scenario: 依開始、截止、狀態與現在算出期間（daily-planning: Calendar API）
//	  Given 現在是台灣時間 2026-12-16 10:00 與各種待辦
//	  When 呼叫 SpanAt
//	  Then 得到期間的起訖、是否畫到今天、逾期起日與階段；沒有日期或已取消的沒有期間
func Test_Todo_SpanAt_Table(t *testing.T) {
	now := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)
	when := func(text string) *When {
		if text == "" {
			return nil
		}
		parsed, err := ParseWhen(text)
		if err != nil {
			t.Fatal(err)
		}
		return &parsed
	}
	tests := []struct {
		name                 string
		status, start, due   string
		wantNone             bool
		start2, end, overdue string
		openEnd              bool
		phase                string
	}{
		{name: "doing started early", status: StatusDoing, start: "2026-12-15 17:39", due: "2026-12-18", start2: "2026-12-15", end: "2026-12-18", phase: PhaseInProgress},
		{name: "doing overdue extends to today", status: StatusDoing, start: "2026-12-10", due: "2026-12-13", start2: "2026-12-10", end: "2026-12-16", overdue: "2026-12-14", phase: PhaseInProgress},
		{name: "started after the due date", status: StatusDoing, start: "2026-12-15 09:00", due: "2026-12-10", start2: "2026-12-15", end: "2026-12-16", overdue: "2026-12-15", phase: PhaseInProgress},
		{name: "doing due today is not overdue", status: StatusDoing, start: "2026-12-14", due: "2026-12-16", start2: "2026-12-14", end: "2026-12-16", phase: PhaseInProgress},
		{name: "doing without due runs to today", status: StatusDoing, start: "2026-12-14", start2: "2026-12-14", end: "2026-12-16", openEnd: true, phase: PhaseInProgress},
		{name: "planned start tomorrow", status: StatusOpen, start: "2026-12-17", due: "2026-12-19", start2: "2026-12-17", end: "2026-12-19", phase: PhasePlanned},
		{name: "planned later today", status: StatusOpen, start: "2026-12-16 18:00", due: "2026-12-18", start2: "2026-12-16", end: "2026-12-18", phase: PhasePlanned},
		{name: "start of today without time should start", status: StatusOpen, start: "2026-12-16", due: "2026-12-18", start2: "2026-12-16", end: "2026-12-18", phase: PhaseShouldStart},
		{name: "start passed", status: StatusOpen, start: "2026-12-15", due: "2026-12-18", start2: "2026-12-15", end: "2026-12-18", phase: PhaseShouldStart},
		{name: "start passed and overdue", status: StatusOpen, start: "2026-12-08", due: "2026-12-12", start2: "2026-12-08", end: "2026-12-16", overdue: "2026-12-13", phase: PhaseShouldStart},
		{name: "start passed without due", status: StatusOpen, start: "2026-12-12", start2: "2026-12-12", end: "2026-12-16", openEnd: true, phase: PhaseShouldStart},
		{name: "future start after a passed due date", status: StatusOpen, start: "2026-12-18", due: "2026-12-10", start2: "2026-12-18", end: "2026-12-18", overdue: "2026-12-18", phase: PhasePlanned},
		{name: "future start without due", status: StatusOpen, start: "2026-12-20", start2: "2026-12-20", end: "2026-12-20", phase: PhasePlanned},
		{name: "due only", status: StatusOpen, due: "2026-12-11", start2: "2026-12-11", end: "2026-12-11", phase: PhaseDueOnly},
		{name: "doing without start is due only", status: StatusDoing, due: "2026-12-18", start2: "2026-12-18", end: "2026-12-18", phase: PhaseDueOnly},
		{name: "done is its due date", status: StatusDone, start: "2026-12-10", due: "2026-12-18", start2: "2026-12-18", end: "2026-12-18", phase: PhaseDueOnly},
		{name: "no dates", status: StatusOpen, wantNone: true},
		{name: "done without due", status: StatusDone, start: "2026-12-10", wantNone: true},
		{name: "cancelled", status: StatusCancelled, start: "2026-12-10", due: "2026-12-18", wantNone: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			item := Todo{Status: testCase.status, StartAt: when(testCase.start), DueAt: when(testCase.due)}

			span, ok := item.SpanAt(now)

			if testCase.wantNone {
				if ok {
					t.Fatalf("SpanAt = %+v, want none", span)
				}
				return
			}
			want := Span{Start: testCase.start2, End: testCase.end, OpenEnd: testCase.openEnd, OverdueFrom: testCase.overdue, Phase: testCase.phase}
			if !ok || span != want {
				t.Fatalf("SpanAt = %+v, %v; want %+v", span, ok, want)
			}
		})
	}
}

// Feature: 待辦在行事曆上的期間
//
//	Scenario: 期間與查詢範圍有交集才算涵蓋
//	  Given 12/10 到 12/16 的期間
//	  When 用各種範圍問 Covers
//	  Then 只有和範圍有共同日期的回 true
func Test_Span_Covers_Table(t *testing.T) {
	span := Span{Start: "2026-12-10", End: "2026-12-16"}
	tests := []struct {
		from, to string
		want     bool
	}{
		{"2026-12-01", "2026-12-09", false},
		{"2026-12-01", "2026-12-10", true},
		{"2026-12-12", "2026-12-13", true},
		{"2026-12-16", "2026-12-31", true},
		{"2026-12-17", "2026-12-31", false},
	}
	for _, testCase := range tests {
		if got := span.Covers(testCase.from, testCase.to); got != testCase.want {
			t.Fatalf("Covers(%s, %s) = %v, want %v", testCase.from, testCase.to, got, testCase.want)
		}
	}
}
