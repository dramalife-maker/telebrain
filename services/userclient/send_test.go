package userclient

import (
	"context"
	"errors"
	"testing"

	"telebrain/domain/userclient"

	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// fakeSendAPI answers a send request with the canned updates or error; it never connects to Telegram.
type fakeSendAPI struct {
	requests []*tg.MessagesSendMessageRequest
	failure  error
	// reply builds the updates from the request; nil answers an UpdateMessageID with id 501.
	reply func(request *tg.MessagesSendMessageRequest) tg.UpdatesClass
}

func (api *fakeSendAPI) sendMessage(_ context.Context, request *tg.MessagesSendMessageRequest) (tg.UpdatesClass, error) {
	api.requests = append(api.requests, request)
	if api.failure != nil {
		return nil, api.failure
	}
	if api.reply != nil {
		return api.reply(request), nil
	}
	return &tg.Updates{Updates: []tg.UpdateClass{&tg.UpdateMessageID{ID: 501, RandomID: request.RandomID}}}, nil
}

func newTestSender(api *fakeSendAPI) messageSender {
	book := &peerBook{}
	book.remember(tg.Entities{
		Users:    map[int64]*tg.User{42: {ID: 42, AccessHash: 7}},
		Channels: map[int64]*tg.Channel{777: {ID: 777, AccessHash: 9}},
	})
	return messageSender{api: api, peers: book}
}

// Feature: 建議一鍵代發
//
//	Scenario: 話題與回覆參數正確組進請求
//	  Given 超級群組 -1000000000777 的話題 55，回覆訊息 9001
//	  When 送出文字
//	  Then 請求對象是該頻道、文字照原樣、回覆 9001 並帶話題 55，回傳 Telegram 給的訊息 id
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_MessageSender_Send_BuildsTheTopicReplyRequest(t *testing.T) {
	api := &fakeSendAPI{}
	topic := 55

	id, err := newTestSender(api).send(context.Background(), -1000000000777, &topic, 9001, "請問數量？")

	if err != nil || id != 501 || len(api.requests) != 1 {
		t.Fatalf("id %d, err %v, requests %d", id, err, len(api.requests))
	}
	request := api.requests[0]
	reply, isReply := request.ReplyTo.(*tg.InputReplyToMessage)
	channel, isChannel := request.Peer.(*tg.InputPeerChannel)
	topMsg, hasTop := reply.GetTopMsgID()
	if !isReply || !isChannel || channel.ChannelID != 777 || channel.AccessHash != 9 || request.Message != "請問數量？" ||
		reply.ReplyToMsgID != 9001 || !hasTop || topMsg != 55 || request.RandomID == 0 {
		t.Fatalf("request %+v reply %+v", request, request.ReplyTo)
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 沒有回覆對象或話題時各自省略
//	  Given 私訊、沒有回覆；話題中沒有回覆；一般群組有回覆沒有話題
//	  When 送出
//	  Then 私訊請求沒有 reply；話題中沒有回覆的以話題訊息當回覆目標；有回覆沒話題的不帶 top_msg_id
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_MessageSender_Send_OmitsTheMissingParts(t *testing.T) {
	topic := 55
	cases := []struct {
		name      string
		chatID    int64
		topicID   *int
		replyTo   int64
		wantReply int
		wantTop   bool
	}{
		{name: "private chat without a reply", chatID: 42},
		{name: "topic without a reply", chatID: -1000000000777, topicID: &topic, wantReply: 55},
		{name: "basic group reply", chatID: -123, replyTo: 12, wantReply: 12},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakeSendAPI{}

			_, err := newTestSender(api).send(context.Background(), testCase.chatID, testCase.topicID, testCase.replyTo, "hi")

			if err != nil || len(api.requests) != 1 {
				t.Fatalf("err %v, requests %d", err, len(api.requests))
			}
			reply, isReply := api.requests[0].ReplyTo.(*tg.InputReplyToMessage)
			if testCase.wantReply == 0 {
				if api.requests[0].ReplyTo != nil {
					t.Fatalf("reply %+v", api.requests[0].ReplyTo)
				}
				return
			}
			_, hasTop := reply.GetTopMsgID()
			if !isReply || reply.ReplyToMsgID != testCase.wantReply || hasTop != (testCase.topicID != nil && testCase.replyTo != 0) {
				t.Fatalf("reply %+v (top %v)", reply, hasTop)
			}
		})
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 訊息 id 取自私訊的短回應與一般更新
//	  Given 私訊回 UpdateShortSentMessage；頻道回 UpdateNewChannelMessage 而沒有 UpdateMessageID
//	  When 送出
//	  Then 各回傳對應的訊息 id；沒有任何訊息 id 時回錯誤
func Test_MessageSender_Send_ReadsTheMessageIDFromTheUpdates(t *testing.T) {
	cases := []struct {
		name   string
		chatID int64
		reply  tg.UpdatesClass
		want   int64
		fails  bool
	}{
		{name: "short sent message", chatID: 42, reply: &tg.UpdateShortSentMessage{ID: 88}, want: 88},
		{name: "new channel message", chatID: -1000000000777, reply: &tg.Updates{Updates: []tg.UpdateClass{
			&tg.UpdateNewChannelMessage{Message: &tg.Message{ID: 91, Out: true}},
		}}, want: 91},
		{name: "no id at all", chatID: 42, reply: &tg.Updates{}, fails: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakeSendAPI{reply: func(*tg.MessagesSendMessageRequest) tg.UpdatesClass { return testCase.reply }}

			id, err := newTestSender(api).send(context.Background(), testCase.chatID, nil, 0, "hi")

			if (err != nil) != testCase.fails || id != testCase.want {
				t.Fatalf("id %d, err %v", id, err)
			}
		})
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: Telegram 的限流錯誤轉成型別
//	  Given 假的 RPC 回 FLOOD_WAIT_120、PEER_FLOOD 與其他錯誤（不連線）
//	  When 送出
//	  Then 分別得到 FloodWaitError{120}、PeerFloodError 與原錯誤；每次都只送一次、不重試
//
// spectra-scenario: advice-send / Flood wait is reported and recorded
func Test_MessageSender_Send_ConvertsTelegramErrors(t *testing.T) {
	other := errors.New("boom")
	cases := []struct {
		name    string
		failure error
		check   func(error) bool
	}{
		{name: "flood wait", failure: tgerr.New(420, "FLOOD_WAIT_120"), check: func(err error) bool {
			var wait *userclient.FloodWaitError
			return errors.As(err, &wait) && wait.Seconds == 120
		}},
		{name: "peer flood", failure: tgerr.New(400, "PEER_FLOOD"), check: func(err error) bool {
			var flood *userclient.PeerFloodError
			return errors.As(err, &flood)
		}},
		{name: "other", failure: other, check: func(err error) bool { return errors.Is(err, other) }},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakeSendAPI{failure: testCase.failure}

			id, err := newTestSender(api).send(context.Background(), 42, nil, 0, "hi")

			if id != 0 || !testCase.check(err) || len(api.requests) != 1 {
				t.Fatalf("id %d, err %v, requests %d", id, err, len(api.requests))
			}
		})
	}
}

// Feature: 建議一鍵代發
//
//	Scenario: 沒有連線時回未就緒錯誤，不送
//	  Given 沒有發佈連線的 Hub，與發佈了不能送訊息的連線的 Hub
//	  When 送出
//	  Then 都回 ErrNotConnected
//
// spectra-scenario: advice-send / Reply draft is sent as a reply
func Test_Sender_SendText_NeedsAConnectionThatCanSend(t *testing.T) {
	hub := userclient.NewHub()
	sender := Sender{Hub: hub}
	_, withoutLive := sender.SendText(context.Background(), 1, nil, 0, "hi")
	hub.SetLive(&documentOnlyLive{})
	_, withReadOnlyLive := sender.SendText(context.Background(), 1, nil, 0, "hi")

	if !errors.Is(withoutLive, userclient.ErrNotConnected) || !errors.Is(withReadOnlyLive, userclient.ErrNotConnected) {
		t.Fatalf("errors %v, %v", withoutLive, withReadOnlyLive)
	}
}

// documentOnlyLive is a connection that reads and cannot send.
type documentOnlyLive struct{}

func (*documentOnlyLive) FetchDocument(context.Context, userclient.DocumentRef, string) error {
	return nil
}

func (*documentOnlyLive) TopicTitle(context.Context, int64, int) (string, bool, error) {
	return "", false, nil
}
