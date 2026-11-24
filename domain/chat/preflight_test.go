package chat_test

import (
	"strings"
	"testing"

	"telebrain/domain/chat"
)

// Feature: group_id 啟動預檢
//
//	Scenario: 依群組種類與 bot 權限分類（go-remaining-parity: Group id preflight and browser launch parity）
//	  Given forum、非 forum 群組、私訊（開或沒開 topics）與不同的 bot 權限
//	  When 分類 group_id 的預檢
//	  Then forum 有管理話題權限為 TopicsReady；forum 不是管理員或沒有管理話題權限為錯誤且訊息指出缺什麼；私訊開 topics 為 PrivateTopicsReady；私訊沒開 topics 與非 forum 群組為 TopicsUnavailable 且不看權限
func Test_ClassifyGroup_Table(t *testing.T) {
	tests := []struct {
		name      string
		chatID    int64
		facts     chat.GroupFacts
		want      chat.TopicsStatus
		wantError string
	}{
		{name: "forum with rights", chatID: -1001, facts: chat.GroupFacts{IsForum: true, IsAdministrator: true, CanManageTopics: true}, want: chat.TopicsReady},
		{name: "forum bot is not an administrator", chatID: -1001, facts: chat.GroupFacts{IsForum: true}, wantError: "不是管理員"},
		{name: "forum administrator without manage topics", chatID: -1001, facts: chat.GroupFacts{IsForum: true, IsAdministrator: true}, wantError: "管理話題（Manage Topics）"},
		{name: "private chat with topics", chatID: 975702961, facts: chat.GroupFacts{IsPrivate: true, BotTopicsEnabled: true}, want: chat.PrivateTopicsReady},
		{name: "private chat without topics", chatID: 975702961, facts: chat.GroupFacts{IsPrivate: true}, want: chat.TopicsUnavailable},
		{name: "non-forum group", chatID: -100, facts: chat.GroupFacts{BotTopicsEnabled: true, IsAdministrator: true, CanManageTopics: true}, want: chat.TopicsUnavailable},
		{name: "non-forum group without rights", chatID: -100, facts: chat.GroupFacts{}, want: chat.TopicsUnavailable},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := chat.ClassifyGroup(testCase.chatID, testCase.facts)

			if testCase.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantError) {
					t.Fatalf("err = %v, want text %q", err, testCase.wantError)
				}
				return
			}
			if err != nil || got != testCase.want {
				t.Fatalf("status %v err %v, want %v", got, err, testCase.want)
			}
		})
	}
}
