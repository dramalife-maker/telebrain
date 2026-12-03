package telegram_test

import (
	"strconv"
	"testing"

	"telebrain/domain/chat"
)

type seenTopic struct {
	chatID int64
	thread string
	name   string
}

// Feature: 話題紀錄
//
//	Scenario: 允許清單外話題的訊息照記話題但不處理（home-thread-picker: Topic outside the allowlist is recorded）
//	  Given 家用群組 -100 只允許話題 42
//	  When 允許的使用者在話題 99（訊息附話題建立訊息，名稱「報價」）傳訊
//	  Then 記下話題 99「報價」；沒有訊息交給大腦
//
//	Scenario: 其他聊天、不允許的使用者、沒有發送者與按鈕按壓都不記（home-thread-picker: Other chats are not recorded）
//	  Given 家用群組 -100
//	  When 聊天 1001、不允許的使用者 8、沒有 from 的訊息、按鈕按壓各一個
//	  Then 沒有任何紀錄
//
// spectra-scenario: home-thread-picker / Topic outside the allowlist is recorded
// spectra-scenario: home-thread-picker / Other chats are not recorded
func Test_Dispatcher_Handle_RecordsTheTopicsOfTheHomeGroup(t *testing.T) {
	var delivered []chat.IncomingMessage
	var recorded []seenTopic
	dispatcher := newDispatcher(t, func(message chat.IncomingMessage) { delivered = append(delivered, message) })
	dispatcher.RecordTopics(-100, func(chatID int64, threadID *string, name string) {
		thread := "general"
		if threadID != nil {
			thread = *threadID
		}
		recorded = append(recorded, seenTopic{chatID: chatID, thread: thread, name: name})
	})
	message := func(update int, body string) {
		dispatcher.Handle(decodeUpdate(t, `{"update_id":`+strconv.Itoa(update)+`,`+body+`}`))
	}

	message(1, `"message":{"message_id":10,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"message_thread_id":99,"text":"秘密內容","reply_to_message":{"message_id":99,"forum_topic_created":{"name":"報價"}}}`)
	outside := len(delivered)
	message(2, `"message":{"message_id":11,"chat":{"id":1001,"type":"private"},"from":{"id":7},"message_thread_id":5,"text":"ping"}`)
	message(3, `"message":{"message_id":12,"chat":{"id":-100,"type":"supergroup"},"from":{"id":8},"message_thread_id":77,"text":"ping"}`)
	message(4, `"message":{"message_id":13,"chat":{"id":-100,"type":"supergroup"},"message_thread_id":78,"text":"ping"}`)
	message(5, `"callback_query":{"id":"c1","from":{"id":7},"message":{"message_id":14,"chat":{"id":-100,"type":"supergroup"},"message_thread_id":79},"data":"x"}`)
	// General（沒有話題與話題 1）、沒有文字的訊息、建立話題的服務訊息
	message(6, `"message":{"message_id":15,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"text":"ping"}`)
	message(7, `"message":{"message_id":16,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"message_thread_id":1,"text":"ping"}`)
	message(8, `"message":{"message_id":17,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"message_thread_id":42}`)
	message(9, `"message":{"message_id":120,"chat":{"id":-100,"type":"supergroup"},"from":{"id":7},"message_thread_id":120,"forum_topic_created":{"name":"日報"}}`)

	want := []seenTopic{{-100, "99", "報價"}, {-100, "general", ""}, {-100, "general", ""}, {-100, "42", ""}, {-100, "120", "日報"}}
	if outside != 0 {
		t.Fatalf("a message outside the topic allowlist was delivered: %+v", delivered)
	}
	if len(recorded) != len(want) {
		t.Fatalf("recorded %+v", recorded)
	}
	for index, topic := range want {
		if recorded[index] != topic {
			t.Fatalf("recorded %+v, want %+v", recorded, want)
		}
	}
}
