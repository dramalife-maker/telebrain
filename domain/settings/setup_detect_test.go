package settings

import "testing"

// Feature: bot token 格式
//
//	Scenario: 數字、冒號、至少 20 個英數字或 _ -
//	  Given 各種字串
//	  When 檢查格式
//	  Then 只有符合形狀的通過
func Test_ValidBotToken_Table(t *testing.T) {
	tests := []struct {
		token string
		want  bool
	}{
		{token: "123456:AAAAAAAAAAAAAAAAAAAA", want: true},
		{token: "123456789:AA_bb-CC1234567890abcdefg", want: true},
		{token: "12345:AAAAAAAAAAAAAAAAAAAA", want: false},
		{token: "123456:AAAAAAAAAAAAAAAAAAA", want: false},
		{token: "123456:AAAAAAAAAA/AAAAAAAAAA", want: false},
		{token: " 123456:AAAAAAAAAAAAAAAAAAAA", want: false},
		{token: "123456:AAAAAAAAAAAAAAAAAAAA/getMe", want: false},
		{token: "", want: false},
		{token: SecretMask, want: false},
	}
	for _, testCase := range tests {
		if got := ValidBotToken(testCase.token); got != testCase.want {
			t.Errorf("ValidBotToken(%q) = %v, want %v", testCase.token, got, testCase.want)
		}
	}
}
