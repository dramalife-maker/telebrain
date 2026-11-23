package userclient

import (
	"testing"

	"github.com/gotd/td/tg"
)

// Feature: 使用者帳號活連線
//
//	Scenario: 依對話收到的實體記住 InputPeer，查不到時依 id 形狀退回（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 看過使用者 7（hash 99）、頻道 5（hash 77）、一般群組 3
//	  When 以 Bot API dialog id 取 peer
//	  Then 使用者 7 與頻道 -1000000000005 帶各自的 hash，群組 -3 是 InputPeerChat；沒看過的頻道與使用者帶 hash 0
func Test_PeerBook_ResolvesDialogIDs(t *testing.T) {
	book := &peerBook{}
	book.remember(tg.Entities{
		Users:    map[int64]*tg.User{7: {ID: 7, AccessHash: 99}},
		Channels: map[int64]*tg.Channel{5: {ID: 5, AccessHash: 77}},
		Chats:    map[int64]*tg.Chat{3: {ID: 3}},
	})
	tests := []struct {
		name     string
		dialogID int64
		want     tg.InputPeerClass
	}{
		{"known user", 7, &tg.InputPeerUser{UserID: 7, AccessHash: 99}},
		{"known channel", -1_000_000_000_005, &tg.InputPeerChannel{ChannelID: 5, AccessHash: 77}},
		{"known group", -3, &tg.InputPeerChat{ChatID: 3}},
		{"unseen channel", -1_000_000_000_006, &tg.InputPeerChannel{ChannelID: 6}},
		{"unseen user", 8, &tg.InputPeerUser{UserID: 8}},
		{"unseen group", -4, &tg.InputPeerChat{ChatID: 4}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := book.peer(testCase.dialogID)

			if got.String() != testCase.want.String() {
				t.Fatalf("peer = %v, want %v", got, testCase.want)
			}
		})
	}
}

func documentMessage(id int, media tg.MessageMediaClass) *tg.Message {
	return &tg.Message{ID: id, Media: media}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 從訊息回應取出指定訊息的文件，訊息不存在或不是文件都回錯誤（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 含訊息 9 的回應：文件、照片、空訊息，以及另一則訊息 10
//	  When 取訊息 9 的文件
//	  Then 文件訊息得到該文件；照片、空訊息、不在回應裡的訊息都回錯誤
func Test_DocumentOf_Table(t *testing.T) {
	document := &tg.Document{ID: 1, AccessHash: 2}
	tests := []struct {
		name     string
		messages []tg.MessageClass
		id       int
		want     bool
	}{
		{"document", []tg.MessageClass{documentMessage(10, nil), documentMessage(9, &tg.MessageMediaDocument{Document: document})}, 9, true},
		{"photo", []tg.MessageClass{documentMessage(9, &tg.MessageMediaPhoto{})}, 9, false},
		{"empty message", []tg.MessageClass{&tg.MessageEmpty{ID: 9}}, 9, false},
		{"another message only", []tg.MessageClass{documentMessage(10, &tg.MessageMediaDocument{Document: document})}, 9, false},
		{"document without a body", []tg.MessageClass{documentMessage(9, &tg.MessageMediaDocument{Document: &tg.DocumentEmpty{ID: 1}})}, 9, false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := documentOf(&tg.MessagesMessages{Messages: testCase.messages}, testCase.id)

			if (err == nil) != testCase.want || (testCase.want && got != document) {
				t.Fatalf("document %v, err %v, want ok %v", got, err, testCase.want)
			}
		})
	}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 只接受 id 相符、未缺名、非空白的 topic 標題（go-remaining-parity: Advice source labels look up topic names）
//	  Given 各種 forum topic 回應
//	  When 取 topic 6 的標題
//	  Then 相符且有標題的得到去空白後的標題；別的 topic、title_missing、空白、已刪除、沒有 topic 都沒有
func Test_ForumTopicTitle_Table(t *testing.T) {
	tests := []struct {
		name   string
		topics []tg.ForumTopicClass
		want   string
		found  bool
	}{
		{"matching", []tg.ForumTopicClass{&tg.ForumTopic{ID: 6, Title: " 活動名單 "}}, "活動名單", true},
		{"picks the matching one", []tg.ForumTopicClass{&tg.ForumTopic{ID: 5, Title: "別的"}, &tg.ForumTopic{ID: 6, Title: "報價"}}, "報價", true},
		{"another topic", []tg.ForumTopicClass{&tg.ForumTopic{ID: 5, Title: "別的"}}, "", false},
		{"title missing", []tg.ForumTopicClass{&tg.ForumTopic{ID: 6, Title: "x", TitleMissing: true}}, "", false},
		{"blank title", []tg.ForumTopicClass{&tg.ForumTopic{ID: 6, Title: "  "}}, "", false},
		{"deleted", []tg.ForumTopicClass{&tg.ForumTopicDeleted{ID: 6}}, "", false},
		{"none", nil, "", false},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			title, found := forumTopicTitle(testCase.topics, 6)

			if found != testCase.found || title != testCase.want {
				t.Fatalf("title %q found %v, want %q %v", title, found, testCase.want, testCase.found)
			}
		})
	}
}
