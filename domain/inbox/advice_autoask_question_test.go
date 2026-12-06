package inbox

import (
	"strings"
	"testing"
)

// Feature: 自動詢問的問題檢查
//
//	Scenario: 重寫後的問題要通過全部檢查才送出，不合格回原因代碼
//	  Given 規格表列的各種重寫結果，與全形數字、圈號數字、換行、長度與英文字母數的邊界
//	  When 檢查
//	  Then 合格的回正規化後的問題（半形標點換回全形），不合格的回對應的原因代碼
//
// spectra-scenario: advice-auto-ask / New counterpart message allows one more attempt / question checks
func Test_CheckAutoQuestion_Table(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
		code string
	}{
		{"spec pass", "想確認一下，這次需要報價的數量大約多少呢？", "想確認一下，這次需要報價的數量大約多少呢？", ""},
		{"two question marks", "數量多少？交期呢？", "", AutoQuestionMarks},
		{"domain name", "請看 example.com 可以嗎？", "", AutoQuestionChars},
		{"fullwidth at sign", "＠Ben 數量多少？", "", AutoQuestionChars},
		{"arabic digits", "預算是 500 萬嗎？", "", AutoQuestionDigits},
		{"chinese numeral run", "預算是五百萬嗎？", "", AutoQuestionNumerals},
		{"no question mark", "想確認數量", "", AutoQuestionMarks},
		{"zero width space", "想確認\u200b數量？", "", AutoQuestionChars},
		{"fullwidth digits", "電話是０９１２嗎？", "", AutoQuestionDigits},
		{"circled digit", "請看①號嗎？", "", AutoQuestionDigits},
		{"newline", "想確認\n數量？", "", AutoQuestionNewline},
		{"line separator", "想確認\u2028數量？", "", AutoQuestionNewline},
		{"empty", "   ", "", AutoQuestionLength},
		{"question mark only", "？", "？", ""},
		{"120 characters", strings.Repeat("字", 119) + "？", strings.Repeat("字", 119) + "？", ""},
		{"121 characters", strings.Repeat("字", 120) + "？", "", AutoQuestionLength},
		{"20 latin letters", "請問 " + strings.Repeat("a", 20) + " 可以嗎？", "請問 " + strings.Repeat("a", 20) + " 可以嗎？", ""},
		{"21 latin letters", "請問 " + strings.Repeat("a", 21) + " 可以嗎？", "", AutoQuestionChars},
		{"question mark in the middle", "想確認？數量", "", AutoQuestionMarks},
		{"ascii marks are put back to full width", "請問(大約)多少?", "請問（大約）多少？", ""},
		{"compatibility character is normalized first", "請問㈱ABC多少？", "請問（株）ABC多少？", ""},
		{"kana and hangul are allowed", "これは大丈夫ですか？", "これは大丈夫ですか？", ""},
		{"url scheme", "請開 https://x.co 好嗎？", "", AutoQuestionChars},
		{"emoji", "好嗎😀？", "", AutoQuestionChars},
		{"half width space is kept", "請 問？", "請 問？", ""},
		{"single numeral is fine", "一下可以嗎？", "一下可以嗎？", ""},
		{"two numerals are fine", "十一嗎？", "十一嗎？", ""},
		{"three numerals", "三十五嗎？", "", AutoQuestionNumerals},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, code := CheckAutoQuestion(testCase.text)

			if got != testCase.want || code != testCase.code {
				t.Fatalf("got %q code %q, want %q code %q", got, code, testCase.want, testCase.code)
			}
		})
	}
}
