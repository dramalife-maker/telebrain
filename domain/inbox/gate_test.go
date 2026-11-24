package inbox_test

import (
	"testing"

	"telebrain/domain/inbox"
)

// Feature: 收件匣總開關
//
//	Scenario: 設定旗標與 session（或測試 feed）決定擷取是否啟用（go-inbox-capture: Inbox test feed parity）
//	  Given user_client_configured 真假、session 有無效、feed 覆寫有無的組合
//	  When 呼叫 Active
//	  Then 旗標為假一律不啟用；旗標為真時，有效 session 或 feed 覆寫才啟用
func Test_Active_Table(t *testing.T) {
	tests := []struct {
		name         string
		configured   bool
		sessionValid bool
		feed         bool
		want         bool
	}{
		{name: "flag off, session valid", configured: false, sessionValid: true, want: false},
		{name: "flag off, feed", configured: false, feed: true, want: false},
		{name: "flag on, no session", configured: true, want: false},
		{name: "flag on, session valid", configured: true, sessionValid: true, want: true},
		{name: "flag on, feed without session", configured: true, feed: true, want: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := inbox.Active(testCase.configured, testCase.sessionValid, testCase.feed); got != testCase.want {
				t.Fatalf("Active = %v, want %v", got, testCase.want)
			}
		})
	}
}
