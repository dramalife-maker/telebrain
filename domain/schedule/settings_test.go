package schedule_test

import (
	"testing"

	"telebrain/domain/schedule"
)

// Feature: 排程設定
//
//	Scenario: 聊天允許清單判斷以十進位文字比對：清單內的聊天允許，其餘（含空白、非數字、清單為空）都不允許（go-short-lived-agent-hardening: Followups respect the chat allow-list）
//	  Given 允許清單 -1001 與 1001
//	  When 問各種聊天識別
//	  Then 「-1001」「1001」允許；「1002」「」「abc」「 1001」不允許；清單為空時任何聊天都不允許
func Test_Settings_AllowsChat(t *testing.T) {
	settings := schedule.Settings{AllowedChats: []int64{-1001, 1001}}

	allowed := settings.AllowsChat("-1001") && settings.AllowsChat("1001")
	refused := settings.AllowsChat("1002") || settings.AllowsChat("") || settings.AllowsChat("abc") || settings.AllowsChat(" 1001")
	none := schedule.Settings{}.AllowsChat("1001")

	if !allowed || refused || none {
		t.Fatalf("allowed %v, refused %v, empty list allows %v", allowed, refused, none)
	}
}
