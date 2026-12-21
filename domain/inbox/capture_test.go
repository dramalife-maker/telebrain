package inbox_test

import (
	"reflect"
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
//	Scenario: DM 與群組白名單分開，白名單群組的訊息全收，顯示名稱不影響閘門（go-inbox-capture: Inbox capture parity；inbox-capture: Whitelisted group messages are all captured）
//	  Given DM 白名單 [111]、群組白名單 [-100777]（其中一項帶標籤）與各種訊息
//	  When 呼叫 ShouldCapture
//	  Then 只有名單內的聊天被擷取；DM 名單裡的 id 不讓同 id 的群組訊息通過；群組閒聊也擷取，群組紀錄標 group，私訊不標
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
		{name: "whitelisted group, plain chatter", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, Text: body}, want: true},
		{name: "whitelisted group, operator's own message", input: userclient.Observed{MessageID: 1, ChatID: -100777, IsGroup: true, Outgoing: true, Text: body}, want: true},
		{name: "group not on the group list", input: userclient.Observed{MessageID: 1, ChatID: -100888, IsGroup: true, MentionsOperator: true, Text: body}},
		{name: "direct id used as a group", input: userclient.Observed{MessageID: 1, ChatID: 111, IsGroup: true, MentionsOperator: true, Text: body}},
		{name: "group id used as a direct chat", input: userclient.Observed{MessageID: 1, ChatID: -100777, Text: body}},
		{name: "unmappable message", input: userclient.Observed{MessageID: 1, ChatID: 111}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			record, ok := inbox.ShouldCapture(config, testCase.input)

			if ok != testCase.want || (ok && (record.MessageID != 1 || record.Group != testCase.input.IsGroup)) {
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

// Feature: 稱呼標記群組訊息
//
//	Scenario: 群組裡別人的訊息含任一稱呼（不分大小寫）就標 alias；紀錄依 @ > 回覆 > 稱呼標記；自己送出的不判斷
//	  Given 稱呼 ["Power","老大"]、白名單群組與私訊
//	  When 呼叫 ShouldCapture
//	  Then 只提稱呼的訊息標 alias；沒有稱呼、@、回覆的照樣擷取但沒有 to_owner、算沒點名；outgoing 沒有 to_owner
//
// spectra-scenario: inbox-proactive-advice / Message naming the owner is marked
func Test_ShouldCapture_OwnerAliases(t *testing.T) {
	config := settingsdomain.InboxConfig{DMWhitelist: whitelist(111), GroupWhitelist: whitelist(-100), OwnerAliases: []string{"Power", "老大"}}
	group := func(body string) userclient.Observed {
		return userclient.Observed{MessageID: 1, ChatID: -100, IsGroup: true, Text: &body}
	}
	both, replied, own, direct := group("power 看一下"), group("老大看一下"), group("我是 Power"), userclient.Observed{MessageID: 1, ChatID: 111, Text: text("老大在嗎")}
	both.MentionsOperator, replied.RepliesToOperator, own.Outgoing = true, true, true
	cases := map[string]struct {
		input userclient.Observed
		want  *inbox.ToOwner
		kept  bool
	}{
		"alias, other letter case": {group("power 那邊要重做 mock"), &inbox.ToOwner{Kind: inbox.AddressedByAlias, Alias: "Power"}, true},
		"first alias of the list":  {group("老大和 POWER"), &inbox.ToOwner{Kind: inbox.AddressedByAlias, Alias: "Power"}, true},
		"nothing about the owner":  {group("午餐吃什麼"), nil, true},
		"mention over alias":       {both, &inbox.ToOwner{Kind: inbox.AddressedByMention}, true},
		"reply over alias":         {replied, &inbox.ToOwner{Kind: inbox.AddressedByReply}, true},
		"outgoing":                 {own, nil, true},
		"direct message":           {direct, &inbox.ToOwner{Kind: inbox.AddressedByAlias, Alias: "老大"}, true},
	}
	for name, testCase := range cases {
		record, kept := inbox.ShouldCapture(config, testCase.input)

		if kept != testCase.kept || !reflect.DeepEqual(record.ToOwner, testCase.want) || record.Unaddressed() != (testCase.input.IsGroup && !testCase.input.Outgoing && testCase.want == nil) {
			t.Errorf("%s: kept %v, to_owner %+v", name, kept, record.ToOwner)
		}
	}
}
