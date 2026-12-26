package hometopics_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/cmd/rdbms/migrate"
	"telebrain/database/repository"
	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/services/hometopics"
	"telebrain/services/telegram"

	"pkg/rdbms"
)

const homeChat = int64(1001)

// call is one request the fake Bot API got.
type call struct {
	method string
	params map[string]string
}

func (made call) text() string {
	return made.params["text"] + made.params["caption"] + made.params["rich_message"]
}

// botAPI is a Bot API that makes topics from 310 on and fails as told.
type botAPI struct {
	server *httptest.Server

	mutex sync.Mutex
	calls []call
	// broken topics refuse every message; refusal, when set, is what createForumTopic answers; outage answers every
	// sendMessage with this status.
	broken  map[string]string
	refusal string
	outage  int
	// dead makes every topic that is created broken from the start.
	dead        bool
	nextTopic   int
	nextMessage int
}

func newBotAPI(t *testing.T) *botAPI {
	t.Helper()
	api := &botAPI{broken: map[string]string{}, nextTopic: 310, nextMessage: 9000}
	api.server = httptest.NewServer(http.HandlerFunc(api.serve))
	t.Cleanup(api.server.Close)
	return api
}

func (api *botAPI) serve(writer http.ResponseWriter, request *http.Request) {
	params := map[string]string{}
	if strings.HasPrefix(request.Header.Get("Content-Type"), "multipart/") {
		_ = request.ParseMultipartForm(1 << 20)
		for name, values := range request.MultipartForm.Value {
			params[name] = values[0]
		}
	} else {
		content, _ := io.ReadAll(request.Body)
		var raw map[string]json.RawMessage
		_ = json.Unmarshal(content, &raw)
		for name, value := range raw {
			var text string
			if json.Unmarshal(value, &text) != nil {
				text = string(value)
			}
			params[name] = text
		}
	}
	method := request.URL.Path[strings.LastIndex(request.URL.Path, "/")+1:]
	api.mutex.Lock()
	defer api.mutex.Unlock()
	api.calls = append(api.calls, call{method: method, params: params})
	writer.Header().Set("Content-Type", "application/json")
	fail := func(status int, description string) {
		writer.WriteHeader(status)
		_, _ = fmt.Fprintf(writer, `{"ok":false,"error_code":%d,"description":%q}`, status, description)
	}
	thread := params["message_thread_id"]
	switch {
	case method == "createForumTopic" && api.refusal != "":
		fail(http.StatusBadRequest, api.refusal)
	case method == "createForumTopic":
		made := strconv.Itoa(api.nextTopic)
		api.nextTopic++
		if api.dead {
			api.broken[made] = "Bad Request: message thread not found"
		}
		_, _ = fmt.Fprintf(writer, `{"ok":true,"result":{"message_thread_id":%s,"name":%q}}`, made, params["name"])
	case api.outage != 0:
		fail(api.outage, "try again later")
	case api.broken[thread] != "" && strings.HasPrefix(method, "send"):
		fail(http.StatusBadRequest, api.broken[thread])
	default:
		api.nextMessage++
		_, _ = fmt.Fprintf(writer, `{"ok":true,"result":{"message_id":%d}}`, api.nextMessage)
	}
}

func (api *botAPI) set(change func(api *botAPI)) {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	change(api)
}

// taken returns the calls since the last time and forgets them.
func (api *botAPI) taken() []call {
	api.mutex.Lock()
	defer api.mutex.Unlock()
	calls := api.calls
	api.calls = nil
	return calls
}

func creations(calls []call) []string {
	var names []string
	for _, made := range calls {
		if made.method == "createForumTopic" {
			names = append(names, made.params["name"])
		}
	}
	return names
}

// clock is a time the test moves.
type clock struct {
	mutex sync.Mutex
	at    time.Time
}

func (clock *clock) now() time.Time {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	return clock.at
}

func (clock *clock) set(at time.Time) {
	clock.mutex.Lock()
	defer clock.mutex.Unlock()
	clock.at = at
}

func atHour(hour, minute int) time.Time {
	return time.Date(2026, 12, 26, hour, minute, 0, 0, time.FixedZone("Asia/Taipei", 8*3600))
}

// process is one start of telebrain over the same database and Telegram.
type process struct {
	client *telegram.Client
	topics *hometopics.Topics
}

type fixture struct {
	api    *botAPI
	store  *repository.HomeTopicRepository
	clock  *clock
	thread *int64
}

// migrated is an empty database file with every migration, made once for all tests.
var migrated = sync.OnceValues(func() ([]byte, error) {
	directory, err := os.MkdirTemp("", "hometopics")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(directory)
	path := filepath.Join(directory, "topics.db")
	db, err := rdbms.Open(context.Background(), path)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(migrate.Run(context.Background(), db, io.Discard), rdbms.Close(db)); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
})

func newFixture(t *testing.T) *fixture {
	t.Helper()
	content, err := migrated()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "topics.db")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := rdbms.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rdbms.Close(db) })
	return &fixture{api: newBotAPI(t), store: repository.NewHomeTopicRepository(db), clock: &clock{at: atHour(10, 0)}}
}

func (f *fixture) start(t *testing.T) process {
	t.Helper()
	client := telegram.NewClient(f.api.server.URL, "token")
	topics, err := hometopics.Open(t.Context(), client, f.store, hometopics.Home{ChatID: homeChat, ThreadID: f.thread}, f.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	client.UseHomeRouter(topics)
	topics.Fill(t.Context())
	return process{client: client, topics: topics}
}

// say sends text of a kind to the main conversation.
func (running process) say(t *testing.T, kind hometopic.Kind, text string) error {
	t.Helper()
	return running.client.SendMessage(hometopic.To(t.Context(), kind), homeChat, nil, text)
}

func fallbackLine(name string) string {
	return "（「" + name + "」主題暫時送不進去，先送到這裡）"
}

// Feature: 主場私聊的五個主題
//
//	Scenario: 第一次啟動依序建五個主題，每建一個先送不響的開場白再建下一個；問候到「跟協調者聊天」；重啟不再建
//	  Given 還沒有任何主題的私聊主場
//	  When 啟動並送問候，再啟動一次
//	  Then 請求是 建立、開場白 交替五次；問候在 310；第二次啟動沒有請求
//
// spectra-scenario: telegram-home-topics / First start creates five topics
// spectra-scenario: telegram-home-topics / Restart creates nothing
// spectra-scenario: configurable-home-thread / Hello goes to the coordinator topic
func Test_Topics_FirstStartMakesFiveAndRestartNone(t *testing.T) {
	f := newFixture(t)

	running := f.start(t)
	filled := f.api.taken()
	helloErr := running.client.SendMessage(t.Context(), homeChat, nil, "早安")
	hello := f.api.taken()
	f.start(t)
	again := f.api.taken()

	if len(filled) != 10 || !slices.Equal(creations(filled), []string{"跟協調者聊天", "群組摘要", "工作室回報", "待辦與提醒", "收件匣"}) {
		t.Fatalf("the first start made %v", filled)
	}
	for index := 0; index < len(filled); index += 2 {
		opening, thread := filled[index+1], strconv.Itoa(310+index/2)
		if filled[index].method != "createForumTopic" || opening.method != "sendMessage" || opening.params["message_thread_id"] != thread || opening.params["disable_notification"] != "true" || opening.text() == "" {
			t.Fatalf("topic %d: %v then %v", index/2, filled[index], opening)
		}
	}
	if helloErr != nil || len(hello) != 1 || hello[0].params["message_thread_id"] != "310" || hello[0].text() != "早安" || hello[0].params["disable_notification"] != "" {
		t.Fatalf("hello %v: %v", helloErr, hello)
	}
	if len(again) != 0 {
		t.Fatalf("the second start called %v", again)
	}
}

// Feature: 設定指定的主場話題就是「跟協調者聊天」
//
//	Scenario: 只建另外四個；指定的話題寫不進去時不換也不補建，訊息改送主聊天
//	  Given chat.home_thread_id 是 42，一個主題都還沒建
//	  When 啟動、送問候，之後 42 寫不進去再送一則
//	  Then 建四個；問候在 42；後一則在主聊天帶第一行，沒有再建主題
//
// spectra-scenario: telegram-home-topics / Home thread is the coordinator topic
func Test_Topics_ConfiguredHomeThreadIsTheCoordinatorTopic(t *testing.T) {
	f := newFixture(t)
	home := int64(42)
	f.thread = &home

	running := f.start(t)
	made := creations(f.api.taken())
	if err := running.client.SendMessage(t.Context(), homeChat, &home, "早安"); err != nil {
		t.Fatal(err)
	}
	hello := f.api.taken()
	f.api.set(func(api *botAPI) { api.broken["42"] = "Bad Request: message thread not found" })
	err := running.client.SendMessage(t.Context(), homeChat, &home, "官網做到這")
	fallen := f.api.taken()

	if !slices.Equal(made, []string{"群組摘要", "工作室回報", "待辦與提醒", "收件匣"}) || len(hello) != 1 || hello[0].params["message_thread_id"] != "42" {
		t.Fatalf("made %v, hello %v", made, hello)
	}
	if err != nil || len(fallen) != 2 || fallen[1].params["message_thread_id"] != "" || fallen[1].text() != fallbackLine("跟協調者聊天")+"\n官網做到這" {
		t.Fatalf("err %v, calls %v", err, fallen)
	}
}

// Feature: 建立被拒
//
//	Scenario: 啟動時第一個就被拒，這一輪不再建其他的，問候到主聊天
//	  Given createForumTopic 一律回 BOT_TOPIC_WRONG_HOME
//	  When 啟動並送問候
//	  Then 只試一次；問候在主聊天
//
// spectra-scenario: telegram-home-topics / Telegram refuses the first creation
func Test_Topics_RefusedCreationEndsTheStartRound(t *testing.T) {
	f := newFixture(t)
	f.api.refusal = "Bad Request: BOT_TOPIC_WRONG_HOME"

	running := f.start(t)
	made := creations(f.api.taken())
	err := running.client.SendMessage(t.Context(), homeChat, nil, "早安")
	hello := f.api.taken()

	if len(made) != 1 || err != nil || len(hello) != 1 || hello[0].params["message_thread_id"] != "" || !strings.HasSuffix(hello[0].text(), "\n早安") {
		t.Fatalf("made %v, hello %v %v", made, err, hello)
	}
}

// Feature: 啟動不會被卡住的建立拖住
//
//	Scenario: 時限到了就先往下走，剩的不在這一輪建
//	  Given createForumTopic 不回應，時限 50 毫秒
//	  When 補齊主題
//	  Then 時限到就回來，只試一次
//
// spectra-scenario: telegram-home-topics / Telegram refuses the first creation
func Test_Topics_FillStopsAtTheDeadline(t *testing.T) {
	f := newFixture(t)
	bot := &stuckBot{}
	topics, err := hometopics.Open(t.Context(), bot, f.store, hometopics.Home{ChatID: homeChat}, f.clock.now)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	topics.Fill(ctx)

	if ctx.Err() == nil || bot.asked != 1 {
		t.Fatalf("returned before the deadline or asked %d times", bot.asked)
	}
}

type stuckBot struct{ asked int }

func (bot *stuckBot) CreateTopic(ctx context.Context, _ int64, _ string) (int64, error) {
	bot.asked++
	<-ctx.Done()
	return 0, ctx.Err()
}

func (*stuckBot) SendSilently(context.Context, int64, *int64, string) (int64, error) { return 0, nil }

// Feature: 每種訊息到自己的主題
//
//	Scenario: 五種訊息、回答與沒標的各到各的；別的聊天與擁有者自己的話題不動
//	  Given 五個主題都在（310 到 314）
//	  When 送各種標記的訊息，再送到別的聊天、自己開的話題 88、工作室主題的編號
//	  Then 去處照種類；回答主聊天的在主聊天；其他原樣送出
//
// spectra-scenario: telegram-home-topics / Each kind lands in its topic
// spectra-scenario: telegram-home-topics / Schedule to another chat is unchanged
func Test_Topics_EachKindLandsInItsTopic(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.taken()
	for _, step := range []struct {
		kind hometopic.Kind
		want string
	}{
		{hometopic.Coordinator, "310"}, {hometopic.Summaries, "311"}, {hometopic.Studio, "312"},
		{hometopic.Todos, "313"}, {hometopic.Inbox, "314"}, {hometopic.Main, ""},
	} {
		if err := running.say(t, step.kind, "x"); err != nil {
			t.Fatal(err)
		}
		if calls := f.api.taken(); len(calls) != 1 || calls[0].params["message_thread_id"] != step.want || calls[0].text() != "x" {
			t.Errorf("%s went to %v, want %q", step.kind, calls, step.want)
		}
	}
	for _, step := range []struct {
		chat, thread int64
		want         string
	}{{-100123, 7, "7"}, {homeChat, 88, "88"}, {homeChat, 312, "312"}, {homeChat, 0, "314"}} {
		if err := running.client.SendMessage(hometopic.To(t.Context(), hometopic.Inbox), step.chat, &step.thread, "x"); err != nil {
			t.Fatal(err)
		}
		if calls := f.api.taken(); len(calls) != 1 || calls[0].params["message_thread_id"] != step.want {
			t.Errorf("chat %d topic %d went to %v", step.chat, step.thread, calls)
		}
	}
}

// Feature: 被刪掉的主題會補建
//
//	Scenario: 送進去時發現不見了，建新的再送一次；之後都到新的；舊編號打的字還認得
//	  Given 「工作室回報」312 被擁有者刪掉
//	  When 送兩則工作室通知
//	  Then 建一個 315，兩則各到 315 一次；312 與 315 都還是工作室主題
//
// spectra-scenario: telegram-home-topics / Owner deleted a topic
func Test_Topics_DeletedTopicIsReplaced(t *testing.T) {
	for _, description := range []string{"Bad Request: message thread not found", "Bad Request: TOPIC_DELETED", "Bad Request: TOPIC_CLOSED", "Bad Request: TOPIC_ID_INVALID"} {
		t.Run(description, func(t *testing.T) {
			f := newFixture(t)
			running := f.start(t)
			f.api.taken()
			f.api.set(func(api *botAPI) { api.broken["312"] = description })

			first := running.say(t, hometopic.Studio, "第一則")
			calls := f.api.taken()
			second := running.say(t, hometopic.Studio, "第二則")
			later := f.api.taken()

			if first != nil || second != nil || len(calls) != 4 || calls[1].method != "createForumTopic" || calls[1].params["name"] != "工作室回報" ||
				calls[3].params["message_thread_id"] != "315" || calls[3].text() != "第一則" {
				t.Fatalf("errors %v %v, calls %v", first, second, calls)
			}
			if len(later) != 1 || later[0].params["message_thread_id"] != "315" {
				t.Fatalf("the second notice: %v", later)
			}
			for _, running := range []process{running, f.start(t)} {
				for _, thread := range []string{"312", "315"} {
					if kind, isHome := running.topics.Written(homeChat, &thread); !isHome || kind != hometopic.Studio {
						t.Errorf("topic %s is %q %v", thread, kind, isHome)
					}
				}
			}
		})
	}
}

// Feature: 建不起來的主題 6 小時內不再試
//
//	Scenario: 被拒的時間存起來，重啟也算；6 小時後的下一則才再試
//	  Given 「收件匣」314 寫不進去，10:00 補建被拒
//	  When 10:05、12:00 重啟後的 15:59、16:01 各送一則
//	  Then 只有 10:00 與 16:01 呼叫 createForumTopic；每一則都送到主聊天
//
// spectra-scenario: telegram-home-topics / Refused creation is not repeated for 6 hours
func Test_Topics_RefusedCreationWaitsSixHours(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.taken()
	f.api.set(func(api *botAPI) {
		api.broken["314"], api.refusal = "Bad Request: message thread not found", "Bad Request: BOT_TOPIC_WRONG_HOME"
	})
	tried := map[string]int{}
	send := func(at time.Time) {
		f.clock.set(at)
		if err := running.say(t, hometopic.Inbox, "一則建議"); err != nil {
			t.Fatal(err)
		}
		calls := f.api.taken()
		tried[at.Format("15:04")] = len(creations(calls))
		if last := calls[len(calls)-1]; last.params["message_thread_id"] != "" || last.text() != fallbackLine("收件匣")+"\n一則建議" {
			t.Fatalf("%s: %v", at, calls)
		}
	}

	send(atHour(10, 0))
	send(atHour(10, 5))
	f.clock.set(atHour(12, 0))
	running = f.start(t)
	atRestart := creations(f.api.taken())
	send(atHour(15, 59))
	send(atHour(16, 1))

	if len(atRestart) != 0 || tried["10:00"] != 1 || tried["10:05"] != 0 || tried["15:59"] != 0 || tried["16:01"] != 1 {
		t.Fatalf("restart %v, tried %v", atRestart, tried)
	}
}

// Feature: 剛建好就寫不進去的主題
//
//	Scenario: 開場白送不進去就不算建好，也算一次失敗；那個編號打的字還是主場
//	  Given 建立會成功，但新主題一律寫不進去，「工作室回報」也被刪了
//	  When 送兩則工作室通知
//	  Then 只建一次；兩則都在主聊天；新編號記成舊的工作室主題
//
// spectra-scenario: telegram-home-topics / Notice during an outage
// spectra-scenario: telegram-home-topics / Answer to a message typed in a dead topic
func Test_Topics_TopicDeadOnArrivalCountsAsAFailure(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.taken()
	f.api.set(func(api *botAPI) { api.dead, api.broken["312"] = true, "Bad Request: message thread not found" })

	firstErr := running.say(t, hometopic.Studio, "更新隱私權頁做完了")
	first := f.api.taken()
	secondErr := running.say(t, hometopic.Studio, "第二則")
	second := f.api.taken()
	thread := "315"
	kind, isHome := running.topics.Written(homeChat, &thread)

	if firstErr != nil || secondErr != nil || len(creations(first)) != 1 || len(second) != 1 {
		t.Fatalf("errors %v %v, first %v, second %v", firstErr, secondErr, first, second)
	}
	if last := first[len(first)-1]; last.params["message_thread_id"] != "" || last.text() != fallbackLine("工作室回報")+"\n更新隱私權頁做完了" {
		t.Fatalf("the notice: %v", last)
	}
	if !isHome || kind != hometopic.Studio {
		t.Fatalf("topic 315 is %q %v", kind, isHome)
	}
}

// Feature: 不是主題的問題就不換主題
//
//	Scenario: 被限流、伺服器錯誤、連不上時照舊回錯，主題留著，也不走退路
//	  Given 「待辦與提醒」313
//	  When 送出時回 429、500，或連不上
//	  Then 呼叫端收到錯誤，只試一次；恢復後還是送到 313
//
// spectra-scenario: telegram-home-topics / Network error keeps the topic
func Test_Topics_OtherErrorsKeepTheTopic(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.taken()
	for _, status := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadRequest} {
		f.api.set(func(api *botAPI) { api.outage = status })
		err := running.say(t, hometopic.Todos, "x")
		if calls := f.api.taken(); err == nil || len(calls) != 1 {
			t.Fatalf("status %d: %v, calls %v", status, err, calls)
		}
	}
	f.api.set(func(api *botAPI) { api.outage = 0 })
	unreachable := telegram.NewClient("http://127.0.0.1:1", "token")
	unreachable.UseHomeRouter(running.topics)
	offline := unreachable.SendMessage(hometopic.To(t.Context(), hometopic.Todos), homeChat, nil, "x")

	err := running.say(t, hometopic.Todos, "好了")

	if calls := f.api.taken(); offline == nil || err != nil || len(calls) != 1 || calls[0].params["message_thread_id"] != "313" {
		t.Fatalf("offline %v, err %v, calls %v", offline, err, calls)
	}
}

// Feature: 退路的各種訊息
//
//	Scenario: 按鈕、HTML、檔案、rich message、回覆與太長的文字都送得到，第一行說明原因，每則只送一次
//	  Given 「收件匣」寫不進去也補不起來
//	  When 各送一則
//	  Then 文字與說明前面多一行；rich message 與放不下的長文先單獨送那一行；按鈕還在；回覆允許找不到原訊息；之後編輯留著第一行
//
// spectra-scenario: telegram-home-topics / Buttons survive the fallback
func Test_Topics_FallbackOfEveryMessageForm(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.set(func(api *botAPI) {
		api.broken["314"], api.refusal = "Bad Request: message thread not found", "Bad Request: BOT_TOPIC_WRONG_HOME"
	})
	ctx := hometopic.To(t.Context(), hometopic.Inbox)
	if err := running.say(t, hometopic.Inbox, "先讓它知道壞了"); err != nil {
		t.Fatal(err)
	}
	f.api.taken()
	line := fallbackLine("收件匣")
	messenger := telegram.NewMessenger(running.client)
	home := strconv.FormatInt(homeChat, 10)
	send := func(name string, wantCalls int, run func() error) []call {
		t.Helper()
		err := run()
		calls := f.api.taken()
		if err != nil || len(calls) != wantCalls {
			t.Fatalf("%s: %v, calls %v", name, err, calls)
		}
		for _, made := range calls {
			if made.params["message_thread_id"] != "" {
				t.Fatalf("%s went to a topic: %v", name, made)
			}
		}
		return calls
	}

	var sent int64
	keyboard := telegram.InlineKeyboardMarkup{InlineKeyboard: [][]telegram.InlineKeyboardButton{{{Text: "採納", CallbackData: "advice:1"}}}}
	buttons := send("buttons", 1, func() (err error) {
		sent, err = running.client.SendInlineKeyboard(ctx, homeChat, nil, "建議 A-1", keyboard)
		return err
	})
	edited := send("edit", 1, func() error {
		return running.client.EditMessageText(ctx, homeChat, sent, "建議 A-1 已採納", keyboard)
	})
	html := send("html", 1, func() error {
		_, err := messenger.Send(ctx, chat.SendRequest{ChatID: home, Text: "<b>x</b>", Format: chat.FormatHTML})
		return err
	})
	rich := send("rich", 2, func() error {
		_, err := messenger.Send(ctx, chat.SendRequest{ChatID: home, Text: "# 標題", Format: chat.FormatRichMessage})
		return err
	})
	reply := send("reply", 1, func() error {
		_, err := running.client.SendReply(ctx, homeChat, nil, 77, "有新進展")
		return err
	})
	file := filepath.Join(t.TempDir(), "report.txt")
	writeFile(t, file)
	plain := send("file", 1, func() error {
		_, err := messenger.SendFile(ctx, chat.SendFileRequest{ChatID: home, Path: file})
		return err
	})
	long := strings.Repeat("長", 4090)
	split := send("long", 2, func() error {
		_, err := messenger.Send(ctx, chat.SendRequest{ChatID: home, Text: long, Format: chat.FormatPlain})
		return err
	})

	if buttons[0].text() != line+"\n建議 A-1" || !strings.Contains(buttons[0].params["reply_markup"], "advice:1") || edited[0].text() != line+"\n建議 A-1 已採納" {
		t.Errorf("buttons %v, edited %v", buttons, edited)
	}
	if html[0].text() != line+"\n<b>x</b>" || html[0].params["parse_mode"] != "HTML" {
		t.Errorf("html %v", html)
	}
	if rich[0].text() != line || rich[1].method != "sendRichMessage" || !strings.Contains(rich[1].text(), "# 標題") || strings.Contains(rich[1].text(), "暫時") {
		t.Errorf("rich %v", rich)
	}
	if reply[0].text() != line+"\n有新進展" || !strings.Contains(reply[0].params["reply_parameters"], `"allow_sending_without_reply":true`) {
		t.Errorf("reply %v", reply)
	}
	if plain[0].method != "sendDocument" || plain[0].text() != line {
		t.Errorf("file %v", plain)
	}
	if split[0].text() != line || split[1].text() != long {
		t.Errorf("the long text was split as %q and %d characters", split[0].text(), len(split[1].text()))
	}
}

// Feature: 同時送進壞掉的主題
//
//	Scenario: 只補建一個，每則都送到新的那個一次
//	  Given 「工作室回報」被刪了
//	  When 八則同時送
//	  Then createForumTopic 一次；八則都在 315，各一次
//
// spectra-scenario: telegram-home-topics / Owner deleted a topic
func Test_Topics_ConcurrentSendsMakeOneTopic(t *testing.T) {
	f := newFixture(t)
	running := f.start(t)
	f.api.taken()
	f.api.set(func(api *botAPI) { api.broken["312"] = "Bad Request: message thread not found" })

	var group sync.WaitGroup
	for number := range 8 {
		group.Go(func() { _ = running.say(t, hometopic.Studio, "通知 "+strconv.Itoa(number)) })
	}
	group.Wait()

	calls := f.api.taken()
	arrived := map[string]int{}
	for _, made := range calls {
		if made.params["message_thread_id"] == "315" && strings.HasPrefix(made.text(), "通知 ") {
			arrived[made.text()]++
		}
	}
	if len(creations(calls)) != 1 || len(arrived) != 8 {
		t.Fatalf("made %v, arrived %v", creations(calls), arrived)
	}
	for text, times := range arrived {
		if times != 1 {
			t.Errorf("%s arrived %d times", text, times)
		}
	}
}

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("內容"), 0o600); err != nil {
		t.Fatal(err)
	}
}
