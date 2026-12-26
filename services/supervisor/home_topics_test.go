package supervisor_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"telebrain/domain/hometopic"
	"telebrain/services/supervisor"
)

// topicStore keeps no topic; a store with a failure cannot be read.
type topicStore struct{ failure error }

func (store topicStore) List(context.Context, int64) ([]hometopic.Topic, error) {
	return nil, store.failure
}
func (topicStore) Activate(context.Context, int64, hometopic.Kind, int64, time.Time) error {
	return nil
}
func (topicStore) Retire(context.Context, int64, hometopic.Kind, int64, time.Time) error { return nil }
func (topicStore) Refuse(context.Context, int64, hometopic.Kind, int64, time.Time) error { return nil }

// Feature: 主場分主題的開關
//
//	Scenario: 私聊加上 bot 開了主題模式才建主題，而且在問候之前；沒開、群組、讀不到資料時都不建，問候照舊送主場
//	  Given 主場是私聊或群組、getMe 有沒有 has_topics_enabled、存放主題的地方讀不讀得到
//	  When supervisor 啟動
//	  Then 只有私聊加開啟那次建五個，問候在它們之後而且只有一則；其他三種都沒有 createForumTopic，問候照送
//
// spectra-scenario: telegram-home-topics / Topics mode is off
// spectra-scenario: telegram-home-topics / Group home is not split
// spectra-scenario: telegram-home-topics / First start creates five topics
func Test_Supervisor_SplitsOnlyAPrivateHomeInTopicsMode(t *testing.T) {
	private := `{"ok":true,"result":{"id":1001,"type":"private"}}`
	forum := `{"ok":true,"result":{"id":1001,"type":"supergroup","is_forum":true}}`
	member := `{"ok":true,"result":{"status":"creator"}}`
	for _, testCase := range []struct {
		name       string
		chat       string
		topicsMode bool
		store      topicStore
		want       int
	}{
		{name: "private chat in topics mode", chat: private, topicsMode: true, want: 5},
		{name: "topics mode is off", chat: private},
		{name: "forum group", chat: forum, topicsMode: true},
		{name: "the stored topics cannot be read", chat: private, topicsMode: true, store: topicStore{failure: errors.New("database is locked")}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			config, _ := helloSettings(t)
			telegram := newFakeTelegram(t, true)
			telegram.getChat, telegram.getChatMember, telegram.topicsMode = testCase.chat, member, testCase.topicsMode

			startSupervisorBuilt(t, telegram.server.URL, &config, nil, nil, nil, nil, nil, func(dependencies *supervisor.Dependencies) {
				dependencies.HomeTopics = testCase.store
			})

			for deadline := time.Now().Add(waitTimeout); len(telegram.listSent()) <= testCase.want && time.Now().Before(deadline); {
				time.Sleep(20 * time.Millisecond)
			}
			sent := telegram.listSent()
			if made := telegram.countMethod("createForumTopic"); made != testCase.want || len(sent) != testCase.want+1 {
				t.Fatalf("made %d topics, sent %+v", made, sent)
			}
			for index, message := range sent {
				if isHello := index == testCase.want; isHello == message.Silent {
					t.Errorf("message %d is %+v", index, message)
				}
			}
			if hello := sent[testCase.want]; (hello.ThreadID == 0) != (testCase.want == 0) {
				t.Errorf("the greeting went to topic %d", hello.ThreadID)
			}
		})
	}
}
