package userclient_test

import (
	"context"
	"testing"

	"telebrain/domain/userclient"
)

type liveStub struct{}

func (liveStub) FetchDocument(context.Context, userclient.DocumentRef, string) error { return nil }
func (liveStub) TopicTitle(context.Context, int64, int) (string, bool, error) {
	return "", false, nil
}

// Feature: 使用者帳號收訊
//
//	Scenario: hub 發布與收回活連線，並快取查到的 topic 名稱；對話清單清空時 topic 名稱一併清空（go-remaining-parity: Oversized documents fall back to the user client；Advice source labels look up topic names）
//	  Given 空的 hub
//	  When 發布活連線、存 topic 名稱、清空對話清單、收回活連線
//	  Then 發布後讀得到同一個連線；topic 名稱依 chat 與 topic 讀回；清空對話清單後 topic 名稱沒有了；收回後沒有活連線
func Test_Hub_LiveConnectionAndTopicTitles(t *testing.T) {
	hub := userclient.NewHub()
	if hub.Live() != nil {
		t.Fatal("a new hub has a live connection")
	}

	live := liveStub{}
	hub.SetLive(live)
	hub.SetTopicTitle(-1001, 6, "報價")
	title, found := hub.TopicTitle(-1001, 6)
	_, otherChat := hub.TopicTitle(-1002, 6)
	_, otherTopic := hub.TopicTitle(-1001, 7)
	published := hub.Live() == userclient.Live(live)
	hub.ClearDialogs()
	_, afterClear := hub.TopicTitle(-1001, 6)
	hub.SetLive(nil)

	if !published || !found || title != "報價" || otherChat || otherTopic || afterClear || hub.Live() != nil {
		t.Fatalf("published %v, title %q found %v, other chat %v, other topic %v, after clear %v, live %v", published, title, found, otherChat, otherTopic, afterClear, hub.Live())
	}
}
