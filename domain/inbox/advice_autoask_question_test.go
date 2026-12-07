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

// Feature: 自動詢問的問題取行
//
//	Scenario: 產生的文字只取最後一個非空白行；前面的說明不會讓整段被拒
//	  Given 說明段落、「我的提問：」與最後一行問題組成的文字，以及各種換行與空行
//	  When 取最後一行
//	  Then 得到去掉前後空白的最後一個非空白行；全空白時是空字串
//
// spectra-scenario: advice-auto-ask / Explanation before the question is dropped
func Test_LastQuestionLine(t *testing.T) {
	tests := []struct{ name, text, want string }{
		{"explanation before the question", "對方想要新版的 mock。\n\n我的提問：\n想確認一下，新版要以哪一份規格為準呢？\n", "想確認一下，新版要以哪一份規格為準呢？"},
		{"windows line breaks and trailing blanks", "說明\r\n  要哪個版本呢？  \r\n \r\n\t", "要哪個版本呢？"},
		{"one line", "要哪個版本呢？", "要哪個版本呢？"},
		{"blank", " \n\t\n", ""},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := LastQuestionLine(testCase.text); got != testCase.want {
				t.Fatalf("line %q, want %q", got, testCase.want)
			}
		})
	}
}
