package brain_test

import (
	"strings"
	"testing"

	"telebrain/domain/chat"
	settingsdomain "telebrain/domain/settings"
	"telebrain/services/brain"
)

func stringPointer(value string) *string { return &value }

// Feature: 大腦訊息前綴
//
//	Scenario: 前綴帶 chat_id 與 thread（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 一般對話與話題 "42" 的訊息
//	  When 組出前綴
//	  Then 一般對話的 thread 為空字串，話題帶 thread 編號，以換行結尾
func Test_Tag_Table(t *testing.T) {
	tests := []struct {
		name    string
		message chat.IncomingMessage
		want    string
	}{
		{name: "main conversation", message: chat.IncomingMessage{ConversationID: "1001"}, want: "[chat_id=1001 thread=]\n"},
		{name: "topic", message: chat.IncomingMessage{ConversationID: "-100", ThreadID: stringPointer("42")}, want: "[chat_id=-100 thread=42]\n"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := brain.Tag(testCase.message); got != testCase.want {
				t.Fatalf("Tag = %q, want %q", got, testCase.want)
			}
		})
	}
}

// Feature: 大腦開場說明
//
//	Scenario: 預設與自訂模板、稱呼與 agent 清單（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 一個啟用的 agent 與一個停用的 agent
//	  When 以空白、自訂模板（有或沒有 {{agents}}）與稱呼組出開場說明
//	  Then 空白用內建模板；{{operator}} 換成稱呼；{{agents}} 換成啟用 agent 的清單，沒有佔位時附加在結尾
func Test_Briefing_Table(t *testing.T) {
	agents := map[string]settingsdomain.AgentConfig{
		"b-agent": {Enabled: true, GoodAt: "寫程式"},
		"a-agent": {Enabled: true},
		"off":     {Enabled: false, GoodAt: "不該出現"},
	}
	wantList := "  · a-agent：（沒有描述）\n  · b-agent：寫程式"
	tests := []struct {
		name       string
		stored     *string
		salutation *string
		check      func(t *testing.T, got string)
	}{
		{name: "blank template uses the default", stored: stringPointer("  "), check: func(t *testing.T, got string) {
			if !strings.Contains(got, "你是 telebrain 的協調者") || !strings.Contains(got, wantList) || strings.Contains(got, "{{") {
				t.Fatalf("default briefing:\n%s", got)
			}
		}},
		{name: "nil template uses the default", stored: nil, salutation: stringPointer(" 老大 "), check: func(t *testing.T, got string) {
			if !strings.Contains(got, "老大") || strings.Contains(got, "{{operator}}") {
				t.Fatalf("salutation missing:\n%s", got)
			}
		}},
		{name: "custom with placeholder", stored: stringPointer("開場\n{{agents}}\n結尾"), check: func(t *testing.T, got string) {
			if got != "開場\n"+wantList+"\n結尾" {
				t.Fatalf("got %q", got)
			}
		}},
		{name: "custom without placeholder appends the list", stored: stringPointer("只有開場"), check: func(t *testing.T, got string) {
			if got != "只有開場\n\n"+wantList {
				t.Fatalf("got %q", got)
			}
		}},
		{name: "empty salutation clears the placeholder", stored: stringPointer("稱呼：{{operator}}。{{agents}}"), salutation: stringPointer(""), check: func(t *testing.T, got string) {
			if !strings.HasPrefix(got, "稱呼：。") {
				t.Fatalf("got %q", got)
			}
		}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			testCase.check(t, brain.Briefing(testCase.stored, agents, testCase.salutation))
		})
	}
}

// Feature: 回覆截斷
//
//	Scenario: 超長回覆截斷並加註記（go-telegram-brain: Agent session and brain round trip parity）
//	  Given 上限 30 字
//	  When 呼叫 Fit，文字短於或長於上限
//	  Then 短文字原樣；長文字取前 10 字加上截斷註記，總長不超過上限
func Test_Fit_Table(t *testing.T) {
	short := "短文字"
	long := strings.Repeat("字", 100)

	if got := brain.Fit(short, 30); got != short {
		t.Fatalf("short = %q", got)
	}
	got := brain.Fit(long, 30)
	if !strings.HasPrefix(got, strings.Repeat("字", 10)+"\n…（截斷）") || len([]rune(got)) > 30 {
		t.Fatalf("long = %q", got)
	}
}
