package command_test

import (
	"testing"

	"telebrain/domain/command"
)

// Feature: /close 指令解析與文字
//
//	Scenario: /close 不接受參數，用法與拒絕文字固定（go-task-close-topics: Close command parity）
//	  Given 各種 /close 文字
//	  When 解析
//	  Then 無參數解析成 /close、有參數是用法錯誤
func Test_Parse_Close(t *testing.T) {
	for text, want := range map[string]command.Command{
		"/close":        {Kind: command.KindClose},
		"/Close@my_bot": {Kind: command.KindClose},
		"/close now":    {Kind: command.KindClose, IsUsage: true},
	} {
		if got := command.Parse(text); got != want {
			t.Errorf("Parse(%q) = %+v, want %+v", text, got, want)
		}
	}
	if command.CloseUsage != "用法：/close（必須在非 home 的 topic 內下，無參數）" || command.CloseHomeRejected != "不可關閉主場（General／home thread）。" {
		t.Fatalf("close texts = %q %q", command.CloseUsage, command.CloseHomeRejected)
	}
}
