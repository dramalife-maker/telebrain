package inbox_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"telebrain/application/userclient/unit_test/fake"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
	"telebrain/services/inbox"
	service "telebrain/services/userclient"
)

// collector is a Consumer that keeps what it is given.
type collector struct {
	mutex    sync.Mutex
	messages []userclient.Observed
}

func (collected *collector) Observe(_ context.Context, message userclient.Observed) {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()
	collected.messages = append(collected.messages, message)
}

func (collected *collector) snapshot() []userclient.Observed {
	collected.mutex.Lock()
	defer collected.mutex.Unlock()
	return append([]userclient.Observed(nil), collected.messages...)
}

type noDisable struct{}

func (noDisable) Handle(context.Context) error { return nil }

// Feature: 收件匣測試 feed 來源
//
//	Scenario: feed 模式下沒有 session 檔也啟動收訊，feed 的訊息到達下游，群組 @username 被補成 mention（go-inbox-capture: Inbox test feed parity）
//	  Given user_client_configured 為真、沒有 session 檔、feed 先後給兩則訊息
//	  When 啟動收訊服務
//	  Then 下游依序收到兩則；文字含 @alice 的群組訊息 mentions_operator 為真
func Test_FeedMode_DeliversMessagesWithoutASession(t *testing.T) {
	feed := newFeedServer(t, aliceOperator,
		`{"messages":[{"message_id":1,"chat_id":-100777,"is_group":true,"date":"2026-11-22T03:00:00+08:00","text":"@alice 明天開會"}],"next_offset":1}`,
		`{"messages":[{"message_id":2,"chat_id":111,"is_group":false,"date":"2026-11-22T03:01:00+08:00","text":"私訊"}],"next_offset":2}`,
	)
	config := settingsdomain.NewFirstRunConfig()
	config.Inbox.UserClientConfigured = true
	downstream := &collector{}
	running := &service.Service{
		Connect:      inbox.NewFeedConnector(feed.base(t), inbox.FeedOptions{StallGrace: 50 * time.Millisecond}),
		Consumer:     downstream,
		Hub:          userclient.NewHub(),
		Settings:     &fake.Settings{Result: settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}},
		Sessions:     fake.Sessions{IsValid: false},
		SessionPath:  "missing.session",
		Disabler:     noDisable{},
		FeedOverride: true,
		Options:      service.Options{Idle: time.Second},
	}

	stop := running.Start(t.Context(), func(context.Context) {})
	defer stop()

	deadline := time.Now().Add(10 * time.Second)
	for len(downstream.snapshot()) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	got := downstream.snapshot()
	if len(got) != 2 || got[0].MessageID != 1 || !got[0].MentionsOperator || got[1].MessageID != 2 || got[1].MentionsOperator {
		t.Fatalf("downstream %+v", got)
	}
}
