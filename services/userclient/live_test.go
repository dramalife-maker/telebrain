package userclient_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"telebrain/domain/attachment"
	"telebrain/domain/userclient"
	service "telebrain/services/userclient"
)

// fakeLive is the live connection of a source: it records what was asked and answers from its fields.
type fakeLive struct {
	mutex     sync.Mutex
	documents []documentCall
	refs      []userclient.DocumentRef
	topics    []topicCall
	// fail is the error of every call when set.
	fail error
	// titles answers TopicTitle by topic id; a topic without an entry has no title.
	titles map[int]string
	// hold makes TopicTitle wait for the context.
	hold bool
}

type documentCall struct {
	dialogID, messageID int64
	path                string
}

type topicCall struct {
	dialogID int64
	topicID  int
}

func (live *fakeLive) FetchDocument(_ context.Context, ref userclient.DocumentRef, path string) error {
	live.mutex.Lock()
	defer live.mutex.Unlock()
	live.documents = append(live.documents, documentCall{ref.DialogID, ref.MessageID, path})
	live.refs = append(live.refs, ref)
	return live.fail
}

func (live *fakeLive) TopicTitle(ctx context.Context, dialogID int64, topicID int) (string, bool, error) {
	live.mutex.Lock()
	live.topics = append(live.topics, topicCall{dialogID, topicID})
	hold, fail, title, found := live.hold, live.fail, live.titles[topicID], false
	_, found = live.titles[topicID]
	live.mutex.Unlock()
	if hold {
		<-ctx.Done()
		return "", false, ctx.Err()
	}
	return title, found, fail
}

func (live *fakeLive) documentCalls() []documentCall {
	live.mutex.Lock()
	defer live.mutex.Unlock()
	return append([]documentCall(nil), live.documents...)
}

func (live *fakeLive) topicCalls() []topicCall {
	live.mutex.Lock()
	defer live.mutex.Unlock()
	return append([]topicCall(nil), live.topics...)
}

// liveSource is a fake source that is also the live connection.
type liveSource struct {
	*fakeSource
	*fakeLive
}

// Feature: 使用者帳號收訊
//
//	Scenario: 收訊期間發布活連線，結束後收回；沒有活連線能力的來源不發布（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given 一個同時是活連線的來源，和一個普通來源
//	  When 各自收訊、取消
//	  Then 收訊中 hub 有那個活連線；取消後沒有；普通來源收訊中 hub 沒有活連線
func Test_Receiver_PublishesTheLiveConnectionWhileReceiving(t *testing.T) {
	tests := []struct {
		name   string
		source userclient.Source
		live   userclient.Live
	}{
		{name: "live source", source: nil},
		{name: "plain source", source: &fakeSource{}},
	}
	live := &liveSource{fakeSource: &fakeSource{}, fakeLive: &fakeLive{}}
	tests[0].source, tests[0].live = live, live
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			record, hub := &recorder{}, userclient.NewHub()
			record.ready.Store(true)
			receiver := &service.Receiver{
				Connect:  func(context.Context) (userclient.Source, error) { return testCase.source, nil },
				Consumer: record, Hub: hub,
				Ready:   func(context.Context) bool { return record.ready.Load() },
				Disable: func(context.Context) error { return nil }, Alert: func(context.Context) {},
				Options: service.Options{Idle: time.Second, ReconnectBackoff: time.Millisecond, FailureBackoff: time.Millisecond},
			}

			cancel, done := runInBackground(t, receiver)
			waitUntil(t, "receiving", func() bool { return hub.Health().ReceiveActive })
			during := hub.Live()
			cancel()
			done()

			if during != testCase.live || hub.Live() != nil {
				t.Fatalf("during %v, after %v, want %v", during, hub.Live(), testCase.live)
			}
		})
	}
}

// Feature: 過大文件改走 MTProto
//
//	Scenario: 群組用 chat 自己的 dialog，私聊改用 bot 帳號的 dialog；沒有活連線、不知道 bot 帳號或抓取失敗都回錯誤（go-remaining-parity: Oversized documents fall back to the user client）
//	  Given hub 有或沒有活連線，bot user id 為 42 或未知
//	  When 抓群組 -1001 與私聊 555 的訊息 9 到 <路徑>
//	  Then 群組抓 dialog -1001、私聊抓 dialog 42，都帶訊息 9 與路徑；沒有活連線、bot id 未知（私聊）與活連線失敗都回錯誤
func Test_DocumentFallback_PicksThePeer(t *testing.T) {
	tests := []struct {
		name    string
		chatID  int64
		isGroup bool
		botID   int64
		noLive  bool
		fail    error
		want    []documentCall
		wantErr bool
	}{
		{name: "group", chatID: -1001, isGroup: true, botID: 42, want: []documentCall{{-1001, 9, "x.bin"}}},
		{name: "private chat uses the bot", chatID: 555, botID: 42, want: []documentCall{{42, 9, "x.bin"}}},
		{name: "private chat without a bot id", chatID: 555, botID: 0, wantErr: true},
		{name: "group does not need the bot id", chatID: -1001, isGroup: true, want: []documentCall{{-1001, 9, "x.bin"}}},
		{name: "no live connection", chatID: -1001, isGroup: true, noLive: true, wantErr: true},
		{name: "the fetch fails", chatID: -1001, isGroup: true, fail: errors.New("FILE_REFERENCE_EXPIRED"), want: []documentCall{{-1001, 9, "x.bin"}}, wantErr: true},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			hub, live := userclient.NewHub(), &fakeLive{fail: testCase.fail}
			if !testCase.noLive {
				hub.SetLive(live)
			}
			botID := testCase.botID
			fallback := service.DocumentFallback{Hub: hub}.For(func() int64 { return botID })

			err := fallback.FetchMessage(t.Context(), attachment.Source{ChatID: testCase.chatID, IsGroup: testCase.isGroup, MessageID: 9}, "x.bin")

			calls := live.documentCalls()
			if (err != nil) != testCase.wantErr || len(calls) != len(testCase.want) || (len(calls) == 1 && calls[0] != testCase.want[0]) {
				t.Fatalf("err %v, calls %+v, want %+v", err, calls, testCase.want)
			}
		})
	}
}

// Feature: Topic 名稱查詢
//
//	Scenario: 查詢先讀 hub 的快取、再經活連線查；只快取有效名稱；沒有活連線、查詢失敗、查不到、topic id 不合法都沒有名稱（go-remaining-parity: Advice source labels look up topic names）
//	  Given hub 有或沒有活連線與快取
//	  When 查話題名稱
//	  Then 快取命中不連線；查到的名稱去空白後回傳並快取，第二次不再連線；失敗與查不到不快取（下次再試）；topic id 為 0 不連線
func Test_TopicTitles_Table(t *testing.T) {
	tests := []struct {
		name      string
		titles    map[int]string
		fail      error
		noLive    bool
		cached    string
		topicID   int
		want      string
		found     bool
		wantAsked int
	}{
		{name: "cached", cached: "快取", topicID: 6, want: "快取", found: true},
		{name: "found", titles: map[int]string{6: " 報價 "}, topicID: 6, want: "報價", found: true, wantAsked: 1},
		{name: "not found", titles: map[int]string{}, topicID: 6, wantAsked: 2},
		{name: "blank title", titles: map[int]string{6: "  "}, topicID: 6, wantAsked: 2},
		{name: "lookup fails", titles: map[int]string{6: "報價"}, fail: errors.New("CHANNEL_INVALID"), topicID: 6, wantAsked: 2},
		{name: "no live connection", titles: map[int]string{6: "報價"}, noLive: true, topicID: 6},
		{name: "topic id 0", titles: map[int]string{0: "x"}, topicID: 0},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			hub, live := userclient.NewHub(), &fakeLive{titles: testCase.titles, fail: testCase.fail}
			if !testCase.noLive {
				hub.SetLive(live)
			}
			if testCase.cached != "" {
				hub.SetTopicTitle(-1001, 6, testCase.cached)
			}
			titles := service.TopicTitles{Hub: hub}

			got, found := titles.TopicTitle(t.Context(), -1001, testCase.topicID)
			_, again := titles.TopicTitle(t.Context(), -1001, testCase.topicID)

			if found != testCase.found || got != testCase.want || again != testCase.found || len(live.topicCalls()) != testCase.wantAsked {
				t.Fatalf("title %q found %v again %v, asked %d, want %q %v asked %d", got, found, again, len(live.topicCalls()), testCase.want, testCase.found, testCase.wantAsked)
			}
		})
	}
}

// Feature: Topic 名稱查詢
//
//	Scenario: 一次查詢最多等 timeout，逾時算查不到（go-remaining-parity: Advice source labels look up topic names）
//	  Given 一個一直不回的活連線，timeout 20ms
//	  When 查話題名稱
//	  Then 在期限內返回、查不到
func Test_TopicTitles_GivesUpAfterTheTimeout(t *testing.T) {
	hub := userclient.NewHub()
	hub.SetLive(&fakeLive{hold: true})
	titles := service.TopicTitles{Hub: hub, Timeout: 20 * time.Millisecond}
	started := time.Now()

	title, found := titles.TopicTitle(t.Context(), -1001, 6)

	if found || title != "" || time.Since(started) > 5*time.Second {
		t.Fatalf("title %q found %v after %v", title, found, time.Since(started))
	}
}

// Feature: 過大文件改走 MTProto
//
//	Scenario: 寄件人、傳送時間、檔名與大小原樣交給活連線，供它找回同一則訊息（go-remaining-parity: Fallback only fetches a document proven to be the same message）
//	  Given 活連線與一則寄件人 7、檔名 a.pdf、大小 3000000000 的群組來源
//	  When 抓取
//	  Then 活連線拿到同樣的寄件人、時間、檔名與大小，以及該 dialog 與訊息 id
func Test_DocumentFallback_PassesWhatIdentifiesTheMessage(t *testing.T) {
	hub, live := userclient.NewHub(), &fakeLive{}
	hub.SetLive(live)
	sentAt := time.Date(2026, 11, 24, 2, 0, 0, 0, time.UTC)
	source := attachment.Source{ChatID: -1001, IsGroup: true, MessageID: 9, SenderID: 7, SentAt: sentAt, FileName: "a.pdf", Size: 3_000_000_000}

	err := service.DocumentFallback{Hub: hub}.For(func() int64 { return 42 }).FetchMessage(t.Context(), source, "x.bin")

	want := userclient.DocumentRef{DialogID: -1001, MessageID: 9, SenderID: 7, SentAt: sentAt, FileName: "a.pdf", Size: 3_000_000_000}
	if err != nil || len(live.refs) != 1 || live.refs[0] != want {
		t.Fatalf("err %v, refs %+v, want %+v", err, live.refs, want)
	}
}

// Feature: 建議批次的照片
//
//	Scenario: 沒有連線回報 ErrNotConnected；連著但來源不下載照片是另一種失敗（inbox-advice-images: Photos of an advice batch are downloaded within bounds）
//	  Given 一個沒有活連線的 hub，與一個活連線不支援下載照片的 hub
//	  When 下載照片
//	  Then 前者是 ErrNotConnected；後者是別的錯誤
func Test_PhotoDownloads_TellsNoConnectionFromNoPhotos(t *testing.T) {
	offline, plain := userclient.NewHub(), userclient.NewHub()
	plain.SetLive(&fakeLive{})

	offlineErr := service.PhotoDownloads{Hub: offline}.DownloadPhoto(t.Context(), 1, 2, 3, "x")
	plainErr := service.PhotoDownloads{Hub: plain}.DownloadPhoto(t.Context(), 1, 2, 3, "x")

	if !errors.Is(offlineErr, userclient.ErrNotConnected) || plainErr == nil || errors.Is(plainErr, userclient.ErrNotConnected) {
		t.Fatalf("offline %v, plain %v", offlineErr, plainErr)
	}
}
