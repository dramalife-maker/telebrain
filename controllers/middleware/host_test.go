package middleware

import "testing"

// Feature: 同源與 loopback Host 防護
//
//	Scenario: 無法經 HTTP 客戶端送出的 Host 值（go-runtime-skeleton: Same-origin and loopback guard）
//	  Given 各種 Host 字串，包含非數字 port、缺右括號與多個冒號
//	  When 呼叫 isLoopbackHost
//	  Then 只有 loopback 名稱（可帶數字 port）回 true
func Test_IsLoopbackHost_Table(t *testing.T) {
	tests := []struct {
		host string
		want bool
	}{
		{host: "127.0.0.1", want: true},
		{host: "127.0.0.1:8765", want: true},
		{host: "LOCALHOST:1", want: true},
		{host: "[::1]", want: true},
		{host: "[::1]:8765", want: true},
		{host: "", want: false},
		{host: "127.0.0.1:abc", want: false},
		{host: "127.0.0.1:", want: false},
		{host: "[::1", want: false},
		{host: "[::1]x", want: false},
		{host: "[::1]:x", want: false},
		{host: "::1", want: false},
		{host: "evil.example", want: false},
		{host: "127.0.0.1.evil.example:80", want: false},
	}
	for _, testCase := range tests {
		t.Run(testCase.host, func(t *testing.T) {
			if got := isLoopbackHost(testCase.host); got != testCase.want {
				t.Fatalf("isLoopbackHost(%q) = %v, want %v", testCase.host, got, testCase.want)
			}
		})
	}
}
