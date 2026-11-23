package userclient

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"telebrain/domain/userclient"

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

const (
	superGroup = int64(-1_000_000_000_005)
	basicGroup = int64(-3)
	botDialog  = int64(42)
)

var sentAt = time.Date(2026, 11, 24, 2, 0, 0, 0, time.UTC)

// fakeMessages is the messages API of the user account: it answers from what the test gives and records every call.
type fakeMessages struct {
	// byID and recent are the answers of the channel lookup by id and of the history of a peer.
	byID, recent tg.MessagesMessagesClass
	byIDErr      error
	byIDCalls    int
	historyPeers []tg.InputPeerClass
	historyDate  int
	downloaded   []*tg.Document
	// downloadErr makes download write a partial file and fail.
	downloadErr error
}

func (api *fakeMessages) channelMessage(_ context.Context, _ *tg.InputChannel, _ int) (tg.MessagesMessagesClass, error) {
	api.byIDCalls++
	return api.byID, api.byIDErr
}

func (api *fakeMessages) history(_ context.Context, peer tg.InputPeerClass, offsetDate, _ int) (tg.MessagesMessagesClass, error) {
	api.historyPeers = append(api.historyPeers, peer)
	api.historyDate = offsetDate
	return api.recent, nil
}

func (api *fakeMessages) download(_ context.Context, document *tg.Document, path string) error {
	api.downloaded = append(api.downloaded, document)
	if api.downloadErr != nil {
		_ = os.WriteFile(path, []byte("partial"), 0o600)
	}
	return api.downloadErr
}

func fetcherOf(api *fakeMessages) documentFetcher {
	return documentFetcher{api: api, peers: &peerBook{}, selfID: func() int64 { return 99 }}
}

func pdf(id int64, name string, size int64) *tg.Document {
	return &tg.Document{ID: id, Size: size, Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: name}}}
}

// documentMessage is a message of peer sent at date by sender (0: no from id) carrying document.
func documentMessage(id int, peer tg.PeerClass, sender int64, date time.Time, document *tg.Document) *tg.Message {
	message := &tg.Message{ID: id, PeerID: peer, Date: int(date.Unix())}
	if sender != 0 {
		message.FromID = &tg.PeerUser{UserID: sender}
	}
	if document != nil {
		message.Media = &tg.MessageMediaDocument{Document: document}
	}
	return message
}

func messagesOf(messages ...tg.MessageClass) tg.MessagesMessagesClass {
	return &tg.MessagesMessages{Messages: messages}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 超級群組依 id 以 channels.getMessages 抓取，確認訊息屬於該頻道才下載（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 超級群組 5 裡 id 9 的文件訊息
//	  When 依 DocumentRef 抓取
//	  Then 只呼叫依 id 查詢（沒有查歷史），下載該文件
func Test_FetchDocument_Supergroup_ByID(t *testing.T) {
	document := pdf(1, "a.pdf", 10)
	api := &fakeMessages{byID: messagesOf(documentMessage(9, &tg.PeerChannel{ChannelID: 5}, 7, sentAt, document))}

	err := fetcherOf(api).fetch(t.Context(), userclient.DocumentRef{DialogID: superGroup, MessageID: 9}, "x.bin")

	if err != nil || api.byIDCalls != 1 || len(api.historyPeers) != 0 || len(api.downloaded) != 1 || api.downloaded[0] != document {
		t.Fatalf("err %v, by id %d, history %d, downloaded %v", err, api.byIDCalls, len(api.historyPeers), api.downloaded)
	}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 抓到的訊息不屬於預期的對話、不是該 id、沒有文件或查詢失敗時拒絕，不下載（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 超級群組 5 的查詢，回的訊息屬於別的頻道、別的 id、沒有文件、是私聊的訊息，或查詢出錯
//	  When 依 DocumentRef 抓取
//	  Then 都回錯誤、沒有下載
func Test_FetchDocument_Supergroup_DeclinesWhatIsNotProvenToBeThere(t *testing.T) {
	document := pdf(1, "a.pdf", 10)
	tests := []struct {
		name string
		api  *fakeMessages
	}{
		{"another channel", &fakeMessages{byID: messagesOf(documentMessage(9, &tg.PeerChannel{ChannelID: 6}, 7, sentAt, document))}},
		{"another id", &fakeMessages{byID: messagesOf(documentMessage(10, &tg.PeerChannel{ChannelID: 5}, 7, sentAt, document))}},
		{"no document", &fakeMessages{byID: messagesOf(documentMessage(9, &tg.PeerChannel{ChannelID: 5}, 7, sentAt, nil))}},
		{"a private chat message", &fakeMessages{byID: messagesOf(documentMessage(9, &tg.PeerUser{UserID: 5}, 7, sentAt, document))}},
		{"the lookup fails", &fakeMessages{byIDErr: errors.New("CHANNEL_INVALID")}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := fetcherOf(testCase.api).fetch(t.Context(), userclient.DocumentRef{DialogID: superGroup, MessageID: 9}, "x.bin")

			if err == nil || len(testCase.api.downloaded) != 0 {
				t.Fatalf("err %v, downloaded %v", err, testCase.api.downloaded)
			}
		})
	}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 私聊用 Bot API 的訊息 id 撞到另一則訊息時，不下載那一則；改在預期的 peer 上依寄件人、時間、檔名、大小找到真正的那則（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given bot 帳號的私聊 dialog 42 的最近訊息：id 9（撞號，檔名與大小都不同）與 id 77（寄件人 7、同一時間、檔名 a.pdf、大小 3000000000）
//	  When 以 Bot API 的訊息 id 9 抓取寄件人 7、a.pdf、3000000000
//	  Then 下載的是 id 77 那則；沒有依 id 查詢，只查預期 peer 的歷史
func Test_FetchDocument_PrivateChat_IgnoresACollidingID(t *testing.T) {
	peer := &tg.PeerUser{UserID: botDialog}
	collision := pdf(1, "private-notes.pdf", 5)
	wanted := pdf(2, "a.pdf", 3_000_000_000)
	api := &fakeMessages{recent: messagesOf(documentMessage(9, peer, 7, sentAt, collision), documentMessage(77, peer, 7, sentAt, wanted))}
	ref := userclient.DocumentRef{DialogID: botDialog, MessageID: 9, SenderID: 7, SentAt: sentAt, FileName: "a.pdf", Size: 3_000_000_000}

	err := fetcherOf(api).fetch(t.Context(), ref, "x.bin")

	if err != nil || api.byIDCalls != 0 || len(api.historyPeers) != 1 || len(api.downloaded) != 1 || api.downloaded[0] != wanted {
		t.Fatalf("err %v, by id %d, history %d, downloaded %v", err, api.byIDCalls, len(api.historyPeers), api.downloaded)
	}
	if user, isUser := api.historyPeers[0].(*tg.InputPeerUser); !isUser || user.UserID != botDialog {
		t.Fatalf("history of %v", api.historyPeers[0])
	}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 私聊與一般群組比對寄件人、時間、檔名與大小，任何一項對不上就拒絕（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 預期 peer 的最近訊息只有一則：一項一項與 DocumentRef 不同，或缺少可比對的資料
//	  When 抓取
//	  Then 全部相符才下載（寄件人由 from id、對方私聊的 peer 或自己送出的訊息判定、時間容許 2 秒）；寄件人、時間、檔名、大小、檔名空白、大小為 0、沒有時間、沒有文件的訊息都拒絕，沒有下載
func Test_FetchDocument_PrivateChat_MatchTable(t *testing.T) {
	botPeer := &tg.PeerUser{UserID: botDialog}
	ref := userclient.DocumentRef{DialogID: botDialog, MessageID: 9, SenderID: 7, SentAt: sentAt, FileName: "a.pdf", Size: 100}
	good := func() *tg.Message { return documentMessage(5, botPeer, 7, sentAt, pdf(1, "a.pdf", 100)) }
	tests := []struct {
		name    string
		message *tg.Message
		change  func(*userclient.DocumentRef)
		want    bool
	}{
		{name: "all match", message: good(), want: true},
		{name: "a second off", message: documentMessage(5, botPeer, 7, sentAt.Add(2*time.Second), pdf(1, "a.pdf", 100)), want: true},
		{name: "sent by the operator account without a from id", message: func() *tg.Message {
			message := documentMessage(5, botPeer, 0, sentAt, pdf(1, "a.pdf", 100))
			message.Out = true
			return message
		}(), change: func(ref *userclient.DocumentRef) { ref.SenderID = 99 }, want: true},
		{name: "sent by the other side without a from id", message: documentMessage(5, &tg.PeerUser{UserID: botDialog}, 0, sentAt, pdf(1, "a.pdf", 100)), change: func(ref *userclient.DocumentRef) { ref.SenderID = botDialog }, want: true},
		{name: "another sender", message: documentMessage(5, botPeer, 8, sentAt, pdf(1, "a.pdf", 100))},
		{name: "outgoing message of another account than the sender", message: func() *tg.Message {
			message := documentMessage(5, botPeer, 0, sentAt, pdf(1, "a.pdf", 100))
			message.Out = true
			return message
		}()},
		{name: "ten seconds off", message: documentMessage(5, botPeer, 7, sentAt.Add(10*time.Second), pdf(1, "a.pdf", 100))},
		{name: "another file name", message: documentMessage(5, botPeer, 7, sentAt, pdf(1, "b.pdf", 100))},
		{name: "another size", message: documentMessage(5, botPeer, 7, sentAt, pdf(1, "a.pdf", 101))},
		{name: "no document", message: documentMessage(5, botPeer, 7, sentAt, nil)},
		{name: "the sender gave no file name", message: good(), change: func(ref *userclient.DocumentRef) { ref.FileName = "" }},
		{name: "the size is unknown", message: good(), change: func(ref *userclient.DocumentRef) { ref.Size = 0 }},
		{name: "the time is unknown", message: good(), change: func(ref *userclient.DocumentRef) { ref.SentAt = time.Time{} }},
		{name: "neither side has a name or size", message: documentMessage(5, botPeer, 7, sentAt, pdf(1, "", 0)), change: func(ref *userclient.DocumentRef) { ref.FileName, ref.Size = "", 0 }},
		{name: "neither side has a time", message: documentMessage(5, botPeer, 7, time.Unix(0, 0), pdf(1, "a.pdf", 100)), change: func(ref *userclient.DocumentRef) { ref.SentAt = time.Time{} }},
		{name: "a message of another conversation", message: documentMessage(5, &tg.PeerUser{UserID: 1234}, 7, sentAt, pdf(1, "a.pdf", 100))},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			api := &fakeMessages{recent: messagesOf(testCase.message)}
			wanted := ref
			if testCase.change != nil {
				testCase.change(&wanted)
			}

			err := fetcherOf(api).fetch(t.Context(), wanted, "x.bin")

			if (err == nil) != testCase.want || (len(api.downloaded) == 1) != testCase.want {
				t.Fatalf("err %v, downloaded %v, want download %v", err, api.downloaded, testCase.want)
			}
		})
	}
}

// Feature: 使用者帳號活連線
//
//	Scenario: 一般群組在該群組的 peer 上查歷史；多則相符時取時間最接近的一則（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 一般群組 3 的最近訊息：兩則寄件人、檔名、大小都相符，時間差 2 秒與 1 秒
//	  When 抓取
//	  Then 查的是 InputPeerChat 3 的歷史、查詢的 offset 日期晚於傳送時間；下載時間差 1 秒那則
func Test_FetchDocument_BasicGroup_PicksTheClosestMatch(t *testing.T) {
	peer := &tg.PeerChat{ChatID: 3}
	farther, closer := pdf(1, "a.pdf", 100), pdf(2, "a.pdf", 100)
	api := &fakeMessages{recent: messagesOf(
		documentMessage(5, peer, 7, sentAt.Add(2*time.Second), farther),
		documentMessage(6, peer, 7, sentAt.Add(time.Second), closer),
	)}
	ref := userclient.DocumentRef{DialogID: basicGroup, MessageID: 9, SenderID: 7, SentAt: sentAt, FileName: "a.pdf", Size: 100}

	err := fetcherOf(api).fetch(t.Context(), ref, "x.bin")

	if err != nil || len(api.downloaded) != 1 || api.downloaded[0] != closer || len(api.historyPeers) != 1 || api.historyDate <= int(sentAt.Unix()) {
		t.Fatalf("err %v, downloaded %v, history %v at %d", err, api.downloaded, api.historyPeers, api.historyDate)
	}
	if chat, isChat := api.historyPeers[0].(*tg.InputPeerChat); !isChat || chat.ChatID != 3 {
		t.Fatalf("history of %v", api.historyPeers[0])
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

// Feature: 使用者帳號活連線
//
//	Scenario: 下載中途失敗時回錯誤，不留下半個檔案（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 超級群組的文件，下載寫了一半就失敗
//	  When 抓取
//	  Then 回錯誤，目的路徑沒有檔案
func Test_FetchDocument_FailedDownloadLeavesNoFile(t *testing.T) {
	api := &fakeMessages{
		byID:        messagesOf(documentMessage(9, &tg.PeerChannel{ChannelID: 5}, 7, sentAt, pdf(1, "a.pdf", 10))),
		downloadErr: errors.New("FILE_REFERENCE_EXPIRED"),
	}
	path := filepath.Join(t.TempDir(), "x.bin")

	err := fetcherOf(api).fetch(t.Context(), userclient.DocumentRef{DialogID: superGroup, MessageID: 9}, path)

	_, statErr := os.Stat(path)
	if err == nil || !os.IsNotExist(statErr) {
		t.Fatalf("err %v, stat %v", err, statErr)
	}
}
