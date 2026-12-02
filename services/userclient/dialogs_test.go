package userclient

import (
	"testing"

	"github.com/gotd/td/tg"
)

// Feature: 最近對話清單
//
//	Scenario: dialogs 回應轉成清單：Bot API dialog id、標題、是否群組；沒有 peer 的項目略過（go-user-client: Recent dialogs are listed）
//	  Given 一個私訊、一個舊式群組、一個頻道、一個資料夾項目
//	  When 轉成 dialog 清單
//	  Then 依序得到 777／-500／-1000000000777 三筆，標題為 Bob Chen／舊式群組／工作群，只有後兩者是群組
func Test_DialogList(t *testing.T) {
	dialogs := []tg.DialogClass{
		&tg.Dialog{Peer: &tg.PeerUser{UserID: 777}},
		&tg.Dialog{Peer: &tg.PeerChat{ChatID: 500}},
		&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 777}},
		&tg.DialogFolder{},
	}

	got := dialogList(dialogs, entities)

	wantIDs, wantTitles, wantGroups := []int64{777, -500, -1000000000777}, []string{"Bob Chen", "舊式群組", "工作群"}, []bool{false, true, true}
	if len(got) != 3 {
		t.Fatalf("dialogs = %+v", got)
	}
	for index, dialog := range got {
		if dialog.ChatID != wantIDs[index] || dialog.Title == nil || *dialog.Title != wantTitles[index] || dialog.IsGroup != wantGroups[index] {
			t.Fatalf("dialog %d = %+v", index, dialog)
		}
	}
}

// Feature: 搜尋整個帳號的對話
//
//	Scenario: 下一頁從最後一個對話的置頂訊息位置開始；找不到那則訊息就不再往下讀（inbox-capture: Dialog search over the whole account）
//	  Given 一頁對話：私訊 777（置頂訊息 5）、頻道 777（置頂訊息 9，日期 1700），與一份含或不含訊息 9 的 messages
//	  When 算下一頁的游標
//	  Then 含訊息 9 時得到日期 1700、訊息 9、Bot API 頻道 id；不含時為 nil；訊息 id 相同但 peer 不同的不算
func Test_NextDialogCursor(t *testing.T) {
	dialogs := []tg.DialogClass{
		&tg.Dialog{Peer: &tg.PeerUser{UserID: 777}, TopMessage: 5},
		&tg.Dialog{Peer: &tg.PeerChannel{ChannelID: 777}, TopMessage: 9},
	}
	wanted := &tg.Message{ID: 9, Date: 1700, PeerID: &tg.PeerChannel{ChannelID: 777}}
	otherPeer := &tg.Message{ID: 9, Date: 1800, PeerID: &tg.PeerUser{UserID: 777}}

	found := nextDialogCursor(dialogs, []tg.MessageClass{&tg.Message{ID: 5, Date: 1600, PeerID: &tg.PeerUser{UserID: 777}}, otherPeer, wanted}, entities)
	missing := nextDialogCursor(dialogs, []tg.MessageClass{otherPeer}, entities)

	if found == nil || found.OffsetDate != 1700 || found.OffsetID != 9 || found.OffsetPeerID != -1000000000777 {
		t.Fatalf("found %+v", found)
	}
	if missing != nil {
		t.Fatalf("missing %+v", missing)
	}
}

// Feature: 最近對話清單
//
//	Scenario: 回應的 users 與 chats 依 id 建索引（go-user-client: Recent dialogs are listed）
//	  Given 一個使用者、一個群組、一個頻道與一個未知型別的 chat
//	  When 建索引
//	  Then 三種各自可由 id 取得
func Test_NamesOf(t *testing.T) {
	got := namesOf(
		[]tg.UserClass{&tg.User{ID: 1}, &tg.UserEmpty{ID: 2}},
		[]tg.ChatClass{&tg.Chat{ID: 3}, &tg.Channel{ID: 4}, &tg.ChatEmpty{ID: 5}},
	)

	if got.Users[1] == nil || len(got.Users) != 1 || got.Chats[3] == nil || got.Channels[4] == nil || len(got.Chats) != 1 || len(got.Channels) != 1 {
		t.Fatalf("entities = %+v", got)
	}
}
