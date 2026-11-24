package inbox_test

import (
	"testing"

	"telebrain/domain/inbox"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

func whitelist(ids ...int64) []settingsdomain.InboxWhitelistEntry {
	entries := make([]settingsdomain.InboxWhitelistEntry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, settingsdomain.InboxWhitelistEntry{ChatID: id})
	}
	return entries
}

// Feature: 收件匣擷取閘門
//
//	Scenario: DM 與群組白名單分開，群組訊息需 mention 或回覆操作者，操作者自己送出的群組訊息免 mention，顯示名稱不影響閘門（go-inbox-capture: Inbox capture parity）
//	  Given DM 白名單 [111]、群組白名單 [-100777]（其中一項帶標籤）與各種訊息
//	  When 呼叫 ShouldCapture
//	  Then 只有名單內的聊天被擷取；DM 名單裡的 id 不讓同 id 的群組訊息通過；群組訊息沒有 mention 也沒有回覆時被擋，外送訊息不被擋
func Test_ShouldCapture_Table(t *testing.T) {
	label := "小美"
	config := settingsdomain.InboxConfig{
		DMWhitelist:    []settingsdomain.InboxWhitelistEntry{{ChatID: 111, Label: &label}},
		GroupWhitelist: whitelist(-100777),
	}
	body := text("x")
	tests := []struct {
		name  string
		input userclient.Observed
		want  bool
	}{
		{name: "whitelisted direct message", input: userclient.Observed{MessageID: 1, ChatID: 111, Text: body}, want: true},
		{name: "direct message from another chat", input: userclient.Observed{MessageID: 1, ChatID: 222, Text: body}},
		{name: "whitelisted group, mention", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, MentionsOperator: true, Text: body}, want: true},
		{name: "whitelisted group, reply to the operator", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, RepliesToOperator: true, Text: body}, want: true},
		{name: "whitelisted group, plain chatter", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, Text: body}},
		{name: "whitelisted group, operator's own message", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, Outgoing: true, Text: body}, want: true},
		{name: "group not on the group list", input: userclient.Observed{MessageID: 1, ChatID: -100888, IsGroup: true, MentionsOperator: true, Text: body}},
		{name: "direct id used as a group", input: userclient.Observed{MessageID: 1, ChatID: 111, IsGroup: true, MentionsOperator: true, Text: body}},
		{name: "group id used as a direct chat", input: userclient.Observed{MessageID: 1, ChatID: -100777, Text: body}},
		{name: "unmappable message", input: userclient.Observed{MessageID: 1, ChatID: 111}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			record, ok := inbox.ShouldCapture(config, testCase.input)

			if ok != testCase.want || (ok && record.MessageID != 1) {
				t.Fatalf("ShouldCapture = %+v, %v; want %v", record, ok, testCase.want)
			}
		})
	}
}

// Feature: 收件匣擷取閘門
//
//	Scenario: 兩份名單都空就什麼都不聽（go-inbox-capture: Inbox capture parity）
//	  Given 空白名單
//	  When 呼叫 ShouldCapture
//	  Then 私訊與群組訊息都不擷取
func Test_ShouldCapture_EmptyWhitelistsListenToNothing(t *testing.T) {
	config := settingsdomain.InboxConfig{}

	_, dm := inbox.ShouldCapture(config, userclient.Observed{MessageID: 1, ChatID: 111, Text: text("x")})
	_, group := inbox.ShouldCapture(config, userclient.Observed{MessageID: 1, ChatID: -1, IsGroup: true, MentionsOperator: true, Text: text("x")})

	if dm || group {
		t.Fatalf("dm %v, group %v", dm, group)
	}
}
