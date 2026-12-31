package inbox_test

import (
	"strings"
	"sync"
	"testing"
	"time"

	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

// chatNames answers the chat title of a chat id from titles and records every ask.
type chatNames struct {
	mutex  sync.Mutex
	titles map[int64]string
	asked  int
}

func (names *chatNames) ChatTitle(chatID int64) (string, bool) {
	names.mutex.Lock()
	defer names.mutex.Unlock()
	names.asked++
	title, found := names.titles[chatID]
	return title, found
}

func (names *chatNames) count() int {
	names.mutex.Lock()
	defer names.mutex.Unlock()
	return names.asked
}

// captureUntitled stores a message of the whitelisted chat that carries no chat title.
func (fixture *adviceFixture) captureUntitled(t *testing.T, id int64, minutesAgo int) {
	t.Helper()
	date := fixture.now.Add(-time.Duration(minutesAgo) * time.Minute).Format(time.RFC3339)
	record := domain.Record{MessageID: id, ChatID: adviceChatID, Direction: domain.In, From: str("alice"), Date: date, Text: str("@alice 請處理")}
	if _, err := fixture.store.Append(record); err != nil {
		t.Fatal(err)
	}
}

// Feature: 主動建議
//
//	Scenario: 來源聊天缺名稱時，送出前向使用者帳號查到名稱，通知帶入並存回該筆建議，重新載入後仍在（go-inbox-private-chat-names: Missing chat title is resolved before Advice delivery）
//	  Given 白名單聊天的請求沒有聊天名稱；使用者帳號回報該聊天叫「小美」
//	  When tick
//	  Then 通知的來源是「小美」；重新讀出的批次聊天名稱是「小美」
func Test_AdviceRunner_NamesAnUntitledChatBeforeDelivery(t *testing.T) {
	fixture := newAdviceFixture(t)
	names := &chatNames{titles: map[int64]string{adviceChatID: "小美"}}
	fixture.runner.Chats = names
	fixture.captureUntitled(t, 700, 30)

	delivered := fixture.tick(t)

	notices := fixture.chat.notices()
	active := fixture.active(t)
	if delivered != 1 || len(notices) != 1 || !strings.Contains(notices[0].text, "\n小美 · A-") {
		t.Fatalf("delivered %d, notices %+v", delivered, notices)
	}
	if len(active) != 1 || active[0].SourceChatTitle == nil || *active[0].SourceChatTitle != "小美" {
		t.Fatalf("batch %+v", active)
	}
}

// Feature: 主動建議
//
//	Scenario: 查不到聊天名稱時照常送出、標籤是 id 加「名稱暫時無法取得」且沒有存名稱；已有名稱的不查；已送出的建議事後不改（go-inbox-private-chat-names: Missing chat title is resolved before Advice delivery）
//	  Given 查不到名稱的聊天；另一個已有名稱的聊天
//	  When tick；之後使用者帳號才知道名稱，再 tick 一次
//	  Then 通知的來源是「Chat -100777（名稱暫時無法取得）」且批次沒有聊天名稱；已有名稱的批次不查詢；已送出的批次之後仍沒有名稱，也沒有第二則通知
func Test_AdviceRunner_ChatTitleNotFoundKeepsTheIDLabel_AndSentAdviceIsUnchanged(t *testing.T) {
	missing := newAdviceFixture(t)
	unknown := &chatNames{}
	missing.runner.Chats = unknown
	missing.captureUntitled(t, 701, 30)
	missing.tick(t)
	missing.runner.Chats = &chatNames{titles: map[int64]string{adviceChatID: "遲到的名稱"}}
	missing.now = missing.now.Add(time.Minute)
	missing.tick(t)

	titled := newAdviceFixture(t)
	known := &chatNames{titles: map[int64]string{adviceChatID: "不該用到"}}
	titled.runner.Chats = known
	titled.capture(t, domain.In, 702, 30, "@alice 請處理")
	titled.tick(t)

	notices := missing.chat.notices()
	if len(notices) != 1 || !strings.Contains(notices[0].text, "\nChat -100777（名稱暫時無法取得） · A-") || unknown.count() != 1 {
		t.Fatalf("notices %+v, asks %d", notices, unknown.count())
	}
	if batches := missing.active(t); len(batches) != 1 || batches[0].SourceChatTitle != nil {
		t.Fatalf("batches %+v", batches)
	}
	titledNotices := titled.chat.notices()
	if len(titledNotices) != 1 || !strings.Contains(titledNotices[0].text, "\n工作群 · A-") || known.count() != 0 {
		t.Fatalf("titled notices %+v, asks %d", titledNotices, known.count())
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: hub 記得收訊看過的聊天名稱，HubTitles 先用最近對話、再用看過的名稱（go-inbox-private-chat-names: Missing chat title is resolved before Advice delivery）
//	  Given hub 的最近對話有 -100「群組甲」；另外記了聊天 555 叫「小美」、聊天 556 的名稱是空白
//	  When HubTitles 查 -100、555、556、557
//	  Then 「群組甲」、「小美」；空白與沒看過的查不到
func Test_HubTitles_UseRecentDialogsThenSeenNames(t *testing.T) {
	hub := userclient.NewHub()
	group := "群組甲"
	hub.SetDialogs([]userclient.Dialog{{ChatID: -100, Title: &group}})
	hub.SetChatTitle(555, "小美")
	hub.SetChatTitle(556, "  ")
	titles := inbox.HubTitles{Hub: hub}

	first, firstFound := titles.ChatTitle(-100)
	second, secondFound := titles.ChatTitle(555)
	_, blankFound := titles.ChatTitle(556)
	_, unseenFound := titles.ChatTitle(557)

	if !firstFound || first != "群組甲" || !secondFound || second != "小美" || blankFound || unseenFound {
		t.Fatalf("%q %v, %q %v, blank %v, unseen %v", first, firstFound, second, secondFound, blankFound, unseenFound)
	}
}
