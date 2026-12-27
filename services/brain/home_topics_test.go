package brain_test

import (
	"slices"
	"strings"
	"testing"

	"telebrain/domain/chat"
	"telebrain/domain/heartbeat"
	"telebrain/domain/hometopic"
	"telebrain/services/brain"
)

// topicsOfSends are the texts sent since the first skipped operations with the home topic of each.
func (fixture *fixture) topicsOfSends(skipped int) []string {
	var sent []string
	for _, made := range fixture.messenger.operations()[skipped:] {
		if made.kind == "send" {
			sent = append(sent, string(made.topic)+":"+made.text)
		}
	}
	return sent
}

// Feature: 主場分主題
//
//	Scenario: 同一個回合裡，工作室回報到「工作室回報」，回答擁有者的到他打字的主題；兩個主題打的字進同一個 session，前綴寫出是哪個主題
//	  Given 主對話已有 session，一則工作室回報待送
//	  When 擁有者在「待辦與提醒」寫一則，再在主聊天寫一則
//	  Then 回報標成 studio，兩則佔位訊息各標成 todos 與 main；只開過一個 session；前綴有 topic=待辦與提醒，主聊天那則沒有 topic
//
// spectra-scenario: telegram-home-topics / Studio notice delivered while the owner writes
// spectra-scenario: telegram-home-topics / Owner answers under a report
// spectra-scenario: telegram-home-topics / Handover from a home topic
// spectra-scenario: thread-scoped-sessions / Home topics share one session
// spectra-scenario: home-message-ids / Origin line names the home topic
// spectra-scenario: home-message-ids / Message in a home topic gets an id
func Test_Handle_HomeTopicsShareTheSessionAndAnswerWhereWritten(t *testing.T) {
	notices, home := &studioNotices{}, &fakeHomeMessages{}
	fixture := newFixture(t, func(options *brain.Options) {
		options.Studios = brain.StudioNotices{Pending: notices, Marker: notices}
		options.HomeMessages, options.AdminID = home, "7"
	})
	if err := fixture.brain.Handle(t.Context(), message("開場")); err != nil {
		t.Fatal(err)
	}
	notices.add(1, 3, "整理", "文件整理好了")
	before := len(fixture.messenger.operations())
	inTodos, inMain := message("今天先處理官網"), message("好了嗎")
	inTodos.MessageID, inTodos.HomeTopic = "6", hometopic.Todos
	inMain.MessageID, inMain.HomeTopic = "7", hometopic.Main

	todosErr := fixture.brain.Handle(hometopic.To(t.Context(), hometopic.Todos), inTodos)
	mainErr := fixture.brain.Handle(hometopic.To(t.Context(), hometopic.Main), inMain)

	sent := fixture.topicsOfSends(before)
	if todosErr != nil || mainErr != nil || len(sent) != 3 || !strings.HasPrefix(sent[0], "studio:") || !strings.HasPrefix(sent[1], "todos:") || !strings.HasPrefix(sent[2], "main:") {
		t.Fatalf("errors %v %v, sent %q", todosErr, mainErr, sent)
	}
	sessions, _ := fixture.sessionsPrompted()
	prompts := fixture.backend.snapshotPrompts()
	if len(sessions) != 1 || !slices.Contains(prompts, "[chat_id=1001 thread= msg=H-2 topic=待辦與提醒]\n今天先處理官網") || !slices.Contains(prompts, "[chat_id=1001 thread= msg=H-3]\n好了嗎") {
		t.Fatalf("%d sessions, prompts %q", len(sessions), prompts)
	}
	if recorded := home.all(); len(recorded) != 3 || recorded[1].ThreadID != nil {
		t.Fatalf("recorded %+v", recorded)
	}
}

// Feature: 主場分主題
//
//	Scenario: 心跳提醒與它的檔案失敗通知到「待辦與提醒」
//	  Given 心跳說有事要提醒
//	  When 跑心跳
//	  Then 送出的那則標成 todos
//
// spectra-scenario: telegram-home-topics / Each kind lands in its topic
func Test_RunHeartbeat_GoesToTheReminderTopic(t *testing.T) {
	fixture := newFixture(t, func(*brain.Options) {})
	fixture.streamOnHeartbeat("部署失敗，請查看")

	outcome := fixture.brain.RunHeartbeat(t.Context(), heartbeat.Turn{Prompt: beatPrompt})

	if sent := fixture.topicsOfSends(0); outcome != heartbeat.Delivered || !slices.Equal(sent, []string{"todos:部署失敗，請查看"}) {
		t.Fatalf("outcome %v, sent %q", outcome, sent)
	}
}

// Feature: 訊息前綴
//
//	Scenario: 沒有 H 編號的訊息也寫出主場主題；不在主題裡的不寫
//	  Given 別人轉寄到「工作室回報」的一則，和話題 88 的一則
//	  When 組前綴
//	  Then 前者有 topic=工作室回報，後者跟以前一樣
//
// spectra-scenario: home-message-ids / Origin line names the home topic
func Test_Tag_NamesTheHomeTopic(t *testing.T) {
	own := "88"

	inStudio := brain.HomeTag(chat.IncomingMessage{ConversationID: "1001", HomeTopic: hometopic.Studio}, 0)
	inOwn := brain.HomeTag(chat.IncomingMessage{ConversationID: "1001", ThreadID: &own}, 0)

	if inStudio != "[chat_id=1001 thread= topic=工作室回報]\n" || inOwn != "[chat_id=1001 thread=88]\n" {
		t.Fatalf("tags %q %q", inStudio, inOwn)
	}
}
