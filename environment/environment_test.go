package environment

import (
	"strings"
	"testing"
)

// Feature: Telegram Bot API 替換點
//
//	Scenario: 解析 TELEBRAIN_TELEGRAM_API_URL（go-runtime-skeleton: Running mode status and Telegram connection）
//	  Given 不同的環境變數值
//	  When 呼叫 ResolveTelegramAPIBase
//	  Then 未設或空字串用官方網址；http(s) 網址去掉結尾斜線；其他值回錯誤並點名變數
func Test_ResolveTelegramAPIBase_Table(t *testing.T) {
	tests := []struct {
		name      string
		value     string
		want      string
		wantError bool
	}{
		{name: "unset uses the official API", value: "", want: "https://api.telegram.org"},
		{name: "http base", value: "http://127.0.0.1:8081", want: "http://127.0.0.1:8081"},
		{name: "https base with trailing slash", value: "https://example.test/", want: "https://example.test"},
		{name: "not a url", value: "not a url", wantError: true},
		{name: "unsupported scheme", value: "ftp://example.test", wantError: true},
		{name: "scheme without host", value: "http://", wantError: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ResolveTelegramAPIBase(func(string) string { return testCase.value })

			if testCase.wantError {
				if err == nil || !strings.Contains(err.Error(), "TELEBRAIN_TELEGRAM_API_URL") {
					t.Fatalf("error %v does not name TELEBRAIN_TELEGRAM_API_URL", err)
				}
				return
			}
			if err != nil || got != testCase.want {
				t.Fatalf("ResolveTelegramAPIBase = %q, %v; want %q", got, err, testCase.want)
			}
		})
	}
}

// Feature: 啟動選項
//
//	Scenario: 編譯版本預設值
//	  When 未設定編譯版本
//	  Then Version 回傳 dev
func Test_Version_DefaultsToDev(t *testing.T) {
	if got := Version(); got != "dev" {
		t.Fatalf("Version = %q", got)
	}
}
