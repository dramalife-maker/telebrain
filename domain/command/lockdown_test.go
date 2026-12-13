package command_test

import (
	"strings"
	"testing"

	"telebrain/domain/command"
)

// Feature: /lockdown 指令解析
//
//	Scenario: 無參數的 /lockdown 是緊急暫停，帶參數只回用法，不列入 /help（external-ai-lockdown: Lockdown command pauses every active external AI）
//	  Given 各種寫法
//	  When 解析
//	  Then 無參數（含大寫與 @bot）是 KindLockdown；帶參數標為用法；說明文字沒有 lockdown
func Test_Parse_Lockdown(t *testing.T) {
	for _, text := range []string{"/lockdown", "  /LockDown@telebrain_bot"} {
		if parsed := command.Parse(text); parsed.Kind != command.KindLockdown || parsed.IsUsage {
			t.Errorf("%q parsed as %+v", text, parsed)
		}
	}
	if parsed := command.Parse("/lockdown now"); parsed.Kind != command.KindLockdown || !parsed.IsUsage {
		t.Errorf("with an argument %+v", parsed)
	}
	if strings.Contains(command.Usage(), "lockdown") {
		t.Error("/help names /lockdown")
	}
}
