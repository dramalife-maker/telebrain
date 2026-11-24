package environment

import (
	"strings"
	"testing"
)

// Feature: 收件匣測試 feed 替換點
//
//	Scenario: 解析 TELEBRAIN_INBOX_TEST_FEED_URL（go-inbox-capture: Inbox test feed parity）
//	  Given 不同的環境變數值
//	  When 呼叫 ResolveInboxTestFeedURL
//	  Then 未設或空白為 nil；http(s) 網址原樣回傳；其他值回錯誤並點名變數
func Test_ResolveInboxTestFeedURL_Table(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		want      string
		wantError bool
	}{
		{name: "unset", value: ""},
		{name: "blank", value: "   "},
		{name: "http loopback", value: "http://127.0.0.1:9/feed", want: "http://127.0.0.1:9/feed"},
		{name: "https", value: "https://example.test/v1", want: "https://example.test/v1"},
		{name: "file scheme", value: "file:///tmp/feed", wantError: true},
		{name: "ftp scheme", value: "ftp://example.test", wantError: true},
		{name: "not a url", value: "not a url", wantError: true},
		{name: "scheme without host", value: "http://", wantError: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ResolveInboxTestFeedURL(func(name string) string {
				if name != EnvInboxTestFeedURL {
					t.Errorf("read %q", name)
				}
				return testCase.value
			})

			if testCase.wantError {
				if err == nil || !strings.Contains(err.Error(), EnvInboxTestFeedURL) {
					t.Fatalf("err = %v, want one naming %s", err, EnvInboxTestFeedURL)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if testCase.want == "" && got != nil || testCase.want != "" && (got == nil || got.String() != testCase.want) {
				t.Fatalf("url = %v, want %q", got, testCase.want)
			}
		})
	}
}
