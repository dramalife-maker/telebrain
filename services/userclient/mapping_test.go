package userclient

import (
	"testing"

	"telebrain/domain/userclient"

	"github.com/gotd/td/tg"
)

func text(value string) *string { return &value }

var operator = userclient.Operator{UserID: 42, Username: text("alice")}

var entities = tg.Entities{
	Users: map[int64]*tg.User{
		42:  {ID: 42, FirstName: "Alice", Username: "alice"},
		777: {ID: 777, FirstName: "Bob", LastName: "Chen"},
		888: {ID: 888, Username: "nameless"},
	},
	Chats:    map[int64]*tg.Chat{500: {ID: 500, Title: "舊式群組"}},
	Channels: map[int64]*tg.Channel{777: {ID: 777, Title: "工作群"}},
}

// message builds a message update with the given peer and applies options to it.
func message(peer tg.PeerClass, body string, options ...func(*tg.Message)) *tg.Message {
	built := &tg.Message{ID: 10, PeerID: peer, Message: body, Date: 1785546000}
	for _, option := range options {
		option(built)
	}
	return built
}

func from(userID int64) func(*tg.Message) {
	return func(built *tg.Message) { built.SetFromID(&tg.PeerUser{UserID: userID}) }
}

func outgoing(built *tg.Message) { built.Out = true }

func mentioned(built *tg.Message) { built.Mentioned = true }

func replying(target, top int, forum bool) func(*tg.Message) {
	return func(built *tg.Message) {
		header := &tg.MessageReplyHeader{ForumTopic: forum}
		if target != 0 {
			header.SetReplyToMsgID(target)
		}
		if top != 0 {
			header.SetReplyToTopID(top)
		}
		built.SetReplyTo(header)
	}
}

func withMedia(media tg.MessageMediaClass) func(*tg.Message) {
	return func(built *tg.Message) { built.SetMedia(media) }
}

func document(attributes ...tg.DocumentAttributeClass) tg.MessageMediaClass {
	return &tg.MessageMediaDocument{Document: &tg.Document{Attributes: attributes}}
}

// Feature: 使用者帳號收訊：觀測訊息映射
//
//	Scenario: Update 轉成與 Rust ObservedMessage 欄位一一對應的觀測訊息（go-user-client: Long-lived receive produces observed messages）
//	  Given 群組（含 topic）、舊式群組、私訊、外送、媒體、mention 的訊息 update 與實體名稱
//	  When 映射
//	  Then chat_id 用 Bot API 的 dialog id（使用者為正、群組為負、頻道為 -100 開頭）；is_group、outgoing、from、chat_title、thread_id、reply_to、text、media、mention 旗標與日期（+00:00）依 Rust 規則填入
func Test_Observe_Table(t *testing.T) {
	tests := []struct {
		name  string
		input *tg.Message
		want  userclient.Observed
	}{
		{
			name:  "group text in a forum topic mentioning the operator",
			input: message(&tg.PeerChannel{ChannelID: 777}, "嗨 @Alice 看一下", from(777), replying(6, 6, true), mentioned),
			want: userclient.Observed{MessageID: 10, ChatID: -1000000000777, IsGroup: true, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("工作群"),
				ThreadID: int32Pointer(6), Text: text("嗨 @Alice 看一下"), ReplyTo: int64Pointer(6), MentionsOperator: true},
		},
		{
			name:  "reply inside a topic names the topic by its top message",
			input: message(&tg.PeerChannel{ChannelID: 777}, "好的", from(777), replying(31, 6, true)),
			want: userclient.Observed{MessageID: 10, ChatID: -1000000000777, IsGroup: true, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("工作群"),
				ThreadID: int32Pointer(6), Text: text("好的"), ReplyTo: int64Pointer(31)},
		},
		{
			name:  "reply outside a forum is not a thread",
			input: message(&tg.PeerChat{ChatID: 500}, "收到", from(777), replying(9, 0, false)),
			want: userclient.Observed{MessageID: 10, ChatID: -500, IsGroup: true, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("舊式群組"),
				Text: text("收到"), ReplyTo: int64Pointer(9)},
		},
		{
			name:  "direct message has no from id and is named by the peer",
			input: message(&tg.PeerUser{UserID: 777}, "  午餐？ "),
			want:  userclient.Observed{MessageID: 10, ChatID: 777, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"), Text: text("午餐？")},
		},
		{
			name:  "outgoing direct message is from the operator username",
			input: message(&tg.PeerUser{UserID: 777}, "好", outgoing),
			want:  userclient.Observed{MessageID: 10, ChatID: 777, Outgoing: true, From: text("alice"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"), Text: text("好")},
		},
		{
			name:  "message sent by the operator from another device counts as outgoing and never as a mention",
			input: message(&tg.PeerChat{ChatID: 500}, "@alice 自己提醒", from(42), mentioned),
			want:  userclient.Observed{MessageID: 10, ChatID: -500, IsGroup: true, Outgoing: true, From: text("alice"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("舊式群組"), Text: text("@alice 自己提醒")},
		},
		{
			name:  "username mention is found without the mentioned flag, ignoring letter case",
			input: message(&tg.PeerChat{ChatID: 500}, "ping @ALICE", from(888)),
			want:  userclient.Observed{MessageID: 10, ChatID: -500, IsGroup: true, From: text("nameless"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("舊式群組"), Text: text("ping @ALICE"), MentionsOperator: true},
		},
		{
			name:  "flagged reply without the username is a reply to the operator",
			input: message(&tg.PeerChat{ChatID: 500}, "好喔", from(888), replying(9, 0, false), mentioned),
			want: userclient.Observed{MessageID: 10, ChatID: -500, IsGroup: true, From: text("nameless"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("舊式群組"),
				Text: text("好喔"), ReplyTo: int64Pointer(9), RepliesToOperator: true},
		},
		{
			name: "mention by name entity wins over the reply",
			input: message(&tg.PeerChat{ChatID: 500}, "老闆看一下", from(888), replying(9, 0, false), mentioned, func(built *tg.Message) {
				built.SetEntities([]tg.MessageEntityClass{&tg.MessageEntityMentionName{UserID: 42, Length: 2}})
			}),
			want: userclient.Observed{MessageID: 10, ChatID: -500, IsGroup: true, From: text("nameless"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("舊式群組"),
				Text: text("老闆看一下"), ReplyTo: int64Pointer(9), MentionsOperator: true},
		},
		{
			name:  "flagged message at the root of a topic is a mention, not a reply",
			input: message(&tg.PeerChannel{ChannelID: 777}, "大家看", from(777), replying(6, 0, true), mentioned),
			want: userclient.Observed{MessageID: 10, ChatID: -1000000000777, IsGroup: true, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("工作群"),
				ThreadID: int32Pointer(6), Text: text("大家看"), ReplyTo: int64Pointer(6), MentionsOperator: true},
		},
		{
			name:  "a reply to another message of a topic that names the operator is a mention",
			input: message(&tg.PeerChannel{ChannelID: 777}, "@alice 幫看", from(777), replying(8, 6, true), mentioned),
			want: userclient.Observed{MessageID: 10, ChatID: -1000000000777, IsGroup: true, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("工作群"),
				ThreadID: int32Pointer(6), Text: text("@alice 幫看"), ReplyTo: int64Pointer(8), MentionsOperator: true},
		},
		{
			name:  "document keeps its file name and no text",
			input: message(&tg.PeerUser{UserID: 777}, "", withMedia(document(&tg.DocumentAttributeFilename{FileName: "報價.pdf"}))),
			want: userclient.Observed{MessageID: 10, ChatID: 777, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"),
				MediaKind: text("document"), MediaFileName: text("報價.pdf")},
		},
		{
			name:  "sticker is not a document",
			input: message(&tg.PeerUser{UserID: 777}, "", withMedia(document(&tg.DocumentAttributeSticker{}, &tg.DocumentAttributeFilename{FileName: "s.webp"}))),
			want:  userclient.Observed{MessageID: 10, ChatID: 777, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"), MediaKind: text("sticker")},
		},
		{
			name:  "photo with a caption",
			input: message(&tg.PeerUser{UserID: 777}, "看這張", withMedia(&tg.MessageMediaPhoto{})),
			want:  userclient.Observed{MessageID: 10, ChatID: 777, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"), Text: text("看這張"), MediaKind: text("photo")},
		},
		{
			name:  "self-destructing photo",
			input: message(&tg.PeerUser{UserID: 777}, "", withMedia(&tg.MessageMediaPhoto{TTLSeconds: 10})),
			want:  userclient.Observed{MessageID: 10, ChatID: 777, From: text("Bob Chen"), Date: "2026-08-01T01:00:00+00:00", ChatTitle: text("Bob Chen"), MediaKind: text("photo"), MediaTTLSeconds: 10},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, ok := observe(testCase.input, entities, operator)

			if !ok || !equalObserved(got, testCase.want) {
				t.Fatalf("observed = %+v (%v)\nwant       %+v", got, ok, testCase.want)
			}
		})
	}
}

// Feature: 使用者帳號收訊
//
//	Scenario: Telegram 的 mentioned 旗標原樣記下，自己送出的訊息不記（go-user-client: Long-lived receive produces observed messages）
//	  Given 一則帶旗標的別人訊息、一則不帶旗標的、一則自己送出的帶旗標訊息
//	  When 映射
//	  Then Mentioned 依序為 true、false、false
func Test_Observe_KeepsTheMentionedFlag(t *testing.T) {
	group := &tg.PeerChat{ChatID: 500}
	for name, testCase := range map[string]struct {
		input *tg.Message
		want  bool
	}{
		"flagged":   {message(group, "好", from(888), mentioned), true},
		"unflagged": {message(group, "好", from(888)), false},
		"own":       {message(group, "好", from(42), mentioned), false},
	} {
		got, ok := observe(testCase.input, entities, operator)
		if !ok || got.Mentioned != testCase.want {
			t.Errorf("%s: mentioned = %v (%v), want %v", name, got.Mentioned, ok, testCase.want)
		}
	}
}

// Feature: 使用者帳號收訊：媒體種類
//
//	Scenario: 各種媒體對應到固定的種類名稱，空媒體沒有種類（go-user-client: Long-lived receive produces observed messages）
//	  Given 聯絡人、投票、位置、即時位置、骰子、地點、網頁、空媒體與未知媒體
//	  When 取媒體種類
//	  Then contact／poll／geo／geo／dice／venue／webpage／無／other
func Test_MediaOf_Kinds(t *testing.T) {
	cases := map[string]struct {
		media tg.MessageMediaClass
		want  string
	}{
		"contact": {&tg.MessageMediaContact{}, "contact"}, "poll": {&tg.MessageMediaPoll{}, "poll"}, "geo": {&tg.MessageMediaGeo{}, "geo"},
		"live geo": {&tg.MessageMediaGeoLive{}, "geo"}, "dice": {&tg.MessageMediaDice{}, "dice"}, "venue": {&tg.MessageMediaVenue{}, "venue"},
		"webpage": {&tg.MessageMediaWebPage{}, "webpage"}, "empty": {&tg.MessageMediaEmpty{}, ""}, "none": {nil, ""}, "unsupported": {&tg.MessageMediaUnsupported{}, "other"},
	}

	for name, testCase := range cases {
		kind, fileName := mediaOf(testCase.media)
		if (testCase.want == "" && kind != nil) || (testCase.want != "" && (kind == nil || *kind != testCase.want)) || fileName != nil {
			t.Errorf("%s: kind %v file %v", name, kind, fileName)
		}
	}
}

// Feature: 使用者帳號收訊：無法映射
//
//	Scenario: 沒有可用 peer 的訊息不被觀測（go-user-client: Long-lived receive produces observed messages）
//	  Given 沒有 peer 的訊息 update
//	  When 映射
//	  Then 回傳 false
func Test_Observe_WithoutAPeer(t *testing.T) {
	if _, ok := observe(&tg.Message{ID: 1, Message: "x"}, entities, operator); ok {
		t.Fatal("a message without a peer was observed")
	}
}

func int32Pointer(value int32) *int32 { return &value }

func int64Pointer(value int64) *int64 { return &value }

func equalString(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func equalObserved(left, right userclient.Observed) bool {
	sameThread := (left.ThreadID == nil && right.ThreadID == nil) || (left.ThreadID != nil && right.ThreadID != nil && *left.ThreadID == *right.ThreadID)
	sameReply := (left.ReplyTo == nil && right.ReplyTo == nil) || (left.ReplyTo != nil && right.ReplyTo != nil && *left.ReplyTo == *right.ReplyTo)
	return left.MessageID == right.MessageID && left.ChatID == right.ChatID && left.IsGroup == right.IsGroup && left.Outgoing == right.Outgoing &&
		equalString(left.From, right.From) && left.Date == right.Date && equalString(left.ChatTitle, right.ChatTitle) && sameThread &&
		equalString(left.ThreadTitle, right.ThreadTitle) && equalString(left.Text, right.Text) && equalString(left.MediaKind, right.MediaKind) &&
		equalString(left.MediaFileName, right.MediaFileName) && left.MediaTTLSeconds == right.MediaTTLSeconds && sameReply && left.MentionsOperator == right.MentionsOperator && left.RepliesToOperator == right.RepliesToOperator
}

// Feature: 限時媒體
//
//	Scenario: 限時（閱後即焚）的照片在觀察紀錄帶秒數，一般照片是 0
//	  Given 一則 ttl 10 秒的照片訊息與一則一般照片
//	  When 轉成觀察紀錄
//	  Then MediaTTLSeconds 依序是 10 與 0
func Test_MediaTTLOf_Table(t *testing.T) {
	for media, want := range map[tg.MessageMediaClass]int{
		&tg.MessageMediaPhoto{TTLSeconds: 10}:   10,
		&tg.MessageMediaDocument{TTLSeconds: 5}: 5,
		&tg.MessageMediaPhoto{}:                 0,
		&tg.MessageMediaWebPage{}:               0,
	} {
		if got := mediaTTLOf(media); got != want {
			t.Errorf("mediaTTLOf(%T) = %d, want %d", media, got, want)
		}
	}
}
