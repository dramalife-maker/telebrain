package schedule_test

import (
	"testing"

	"telebrain/domain/schedule"
)

// Feature: 排程實際送達的話題
//
//	Scenario: 送到家用群組、沒有話題（nil 或 0）且有設定主場話題時改用主場話題；其他情況原樣
//	  Given 家用群組 -100123
//	  When 以各種聊天、話題與主場話題呼叫 ResolveThread
//	  Then 只有「家用群組＋nil 或 0＋主場話題大於 0」改成主場話題；明確話題、其他聊天、沒有主場話題、沒有家用群組都不變
//
// spectra-scenario: schedule-management / Home group schedule without topic goes to the home thread
// spectra-scenario: schedule-management / Explicit topic is kept
// spectra-scenario: schedule-management / No home thread configured keeps General
func Test_ResolveThread(t *testing.T) {
	number := func(value int64) *int64 { return &value }
	const home = int64(-100123)
	tests := []struct {
		name       string
		chatID     int64
		thread     *int64
		groupID    int64
		homeThread *int64
		want       *int64
	}{
		{"home group without a thread", home, nil, home, number(42), number(42)},
		{"home group with thread zero", home, number(0), home, number(42), number(42)},
		{"explicit thread", home, number(7), home, number(42), number(7)},
		{"general topic one is explicit", home, number(1), home, number(42), number(1)},
		{"no home thread", home, nil, home, nil, nil},
		{"home thread zero", home, nil, home, number(0), nil},
		{"zero stays without a home thread", home, number(0), home, nil, number(0)},
		{"another chat", -200, nil, home, number(42), nil},
		{"no home group", 0, nil, 0, number(42), nil},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := schedule.ResolveThread(testCase.chatID, testCase.thread, testCase.groupID, testCase.homeThread)

			if (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
				t.Fatalf("thread %v, want %v", got, testCase.want)
			}
		})
	}
}
