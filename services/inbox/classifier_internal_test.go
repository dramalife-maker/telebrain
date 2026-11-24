package inbox

import (
	"errors"
	"testing"
)

// Feature: 請求分類器
//
//	Scenario: 回答必須恰為 yes／no（是／否），引號、粗體標記、空白與句尾標點可去掉，其餘一律不可判讀（go-inbox-candidates: Digest and inbox API parity）
//	  Given 各種分類器回答
//	  When 解析
//	  Then 可判讀的回 true／false，其餘回「無法判讀」的錯誤
func Test_ParseYesNo_Table(t *testing.T) {
	tests := []struct {
		answer  string
		want    bool
		wantErr bool
	}{
		{answer: "yes", want: true},
		{answer: "  Yes.\n", want: true},
		{answer: "**YES**", want: true},
		{answer: "「是」", want: true},
		{answer: "\"no\"", want: false},
		{answer: "No!", want: false},
		{answer: "否。", want: false},
		{answer: "`no`…", want: false},
		{answer: "maybe later", wantErr: true},
		{answer: "yes, because it asks me to send a quote", wantErr: true},
		{answer: "yes no", wantErr: true},
		{answer: "", wantErr: true},
		{answer: "y", wantErr: true},
	}
	for _, testCase := range tests {
		got, err := parseYesNo(testCase.answer)

		if (err != nil) != testCase.wantErr || (err == nil && got != testCase.want) || (err != nil && !errors.Is(err, errUnreadable)) {
			t.Errorf("parseYesNo(%q) = %v, %v; want %v (error %v)", testCase.answer, got, err, testCase.want, testCase.wantErr)
		}
	}
}
