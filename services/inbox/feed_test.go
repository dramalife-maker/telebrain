package inbox_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"telebrain/domain/userclient"
	"telebrain/services/inbox"
)

// feedServer is a fake feed: it records the updates requests and answers them from a script.
type feedServer struct {
	server   *httptest.Server
	mutex    sync.Mutex
	operator string
	status   int
	hold     time.Duration
	batches  []string
	queries  []url.Values
}

func newFeedServer(t *testing.T, operator string, batches ...string) *feedServer {
	t.Helper()
	feed := &feedServer{operator: operator, batches: batches}
	feed.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		feed.mutex.Lock()
		status, hold := feed.status, feed.hold
		feed.mutex.Unlock()
		if status != 0 {
			writer.WriteHeader(status)
			return
		}
		switch request.URL.Path {
		case "/prefix/v1/operator":
			_, _ = writer.Write([]byte(feed.operator))
		case "/prefix/v1/updates":
			feed.mutex.Lock()
			feed.queries = append(feed.queries, request.URL.Query())
			body := `{"messages":[],"next_offset":0}`
			if len(feed.batches) > 0 {
				body, feed.batches = feed.batches[0], feed.batches[1:]
			}
			feed.mutex.Unlock()
			if hold > 0 {
				select {
				case <-time.After(hold):
				case <-request.Context().Done():
					return
				}
			}
			_, _ = writer.Write([]byte(body))
		default:
			http.NotFound(writer, request)
		}
	}))
	t.Cleanup(feed.server.Close)
	return feed
}

func (feed *feedServer) base(t *testing.T) *url.URL {
	t.Helper()
	parsed, err := url.Parse(feed.server.URL + "/prefix/")
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func (feed *feedServer) recorded() []url.Values {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	return append([]url.Values(nil), feed.queries...)
}

func open(t *testing.T, feed *feedServer) userclient.Source {
	t.Helper()
	source, err := inbox.NewFeedConnector(feed.base(t), inbox.FeedOptions{StallGrace: 50 * time.Millisecond})(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(source.Close)
	return source
}

const aliceOperator = `{"user_id":42,"username":"alice"}`

func message(id int, text string, extra string) string {
	return `{"message_id":` + string(rune('0'+id)) + `,"chat_id":-100777,"is_group":true,"outgoing":false,"from":"同事","date":"2026-11-22T03:00:00+08:00","chat_title":"工作群","text":"` + text + `"` + extra + `}`
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: feed 的操作者身分與更新轉成觀測訊息，沿用 next_offset 繼續長輪詢，空回應是心跳（go-inbox-capture: Inbox test feed parity）
//	  Given 回傳兩則訊息（next_offset 2）再回空陣列的 feed，操作者 alice（42）
//	  When 取操作者、連續取三次更新
//	  Then 操作者為 42／alice；前兩次依序是訊息 1、2，欄位對應 feed JSON；第三次是沒有訊息的心跳；請求依序帶 offset 0、2、2，且都有 timeout 參數；最近對話清單回報不可用
func Test_Feed_OperatorAndUpdates(t *testing.T) {
	feed := newFeedServer(t, aliceOperator,
		`{"messages":[`+message(1, "第一則", `,"thread_id":42,"thread_title":"議題","reply_to":9,"media_kind":"document","media_file_name":"a.pdf","mentions_operator":true`)+`,`+message(2, "第二則", `,"replies_to_operator":true`)+`],"next_offset":2}`,
		`{"messages":[],"next_offset":2}`,
	)
	source := open(t, feed)

	operator, operatorErr := source.Operator(t.Context())
	first, firstErr := source.Next(t.Context(), 3*time.Second)
	second, secondErr := source.Next(t.Context(), 3*time.Second)
	third, thirdErr := source.Next(t.Context(), 3*time.Second)
	_, dialogsErr := source.Dialogs(t.Context())

	if operatorErr != nil || operator.UserID != 42 || operator.Username == nil || *operator.Username != "alice" {
		t.Fatalf("operator %+v, %v", operator, operatorErr)
	}
	if firstErr != nil || first.Message == nil || first.Message.MessageID != 1 || first.Message.ChatID != -100777 || !first.Message.IsGroup ||
		first.Message.From == nil || *first.Message.From != "同事" || first.Message.Date != "2026-11-22T03:00:00+08:00" ||
		first.Message.ChatTitle == nil || *first.Message.ChatTitle != "工作群" || first.Message.ThreadID == nil || *first.Message.ThreadID != 42 ||
		first.Message.ThreadTitle == nil || *first.Message.ThreadTitle != "議題" || first.Message.Text == nil || *first.Message.Text != "第一則" ||
		first.Message.ReplyTo == nil || *first.Message.ReplyTo != 9 || first.Message.MediaKind == nil || *first.Message.MediaKind != "document" ||
		first.Message.MediaFileName == nil || *first.Message.MediaFileName != "a.pdf" || !first.Message.MentionsOperator {
		t.Fatalf("first %+v, %v", first.Message, firstErr)
	}
	if secondErr != nil || second.Message == nil || second.Message.MessageID != 2 || !second.Message.RepliesToOperator || second.Message.MentionsOperator {
		t.Fatalf("second %+v, %v", second.Message, secondErr)
	}
	if thirdErr != nil || third.Message != nil {
		t.Fatalf("third %+v, %v", third.Message, thirdErr)
	}
	if dialogsErr == nil {
		t.Fatal("the dialog list must be unavailable in feed mode")
	}
	queries := feed.recorded()
	if len(queries) != 2 || queries[0].Get("offset") != "0" || queries[1].Get("offset") != "2" || queries[0].Get("timeout") != "3" {
		t.Fatalf("queries %v", queries)
	}
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: 群組訊息文字裡的 @username 補上 mentions_operator，不分大小寫；私訊、外送與沒有 username 的操作者不補（go-inbox-capture: Inbox test feed parity）
//	  Given 操作者 alice 與不同型態的訊息
//	  When 取更新
//	  Then 只有「群組、非外送、文字含 @alice」的訊息 mentions_operator 為真
func Test_Feed_FillsMentionsFromTheOperatorUsername(t *testing.T) {
	tests := []struct {
		name     string
		operator string
		message  string
		want     bool
	}{
		{name: "group text with the username", operator: aliceOperator, message: `{"message_id":1,"chat_id":-1,"is_group":true,"date":"d","text":"嗨 @Alice 看一下"}`, want: true},
		{name: "group text without it", operator: aliceOperator, message: `{"message_id":1,"chat_id":-1,"is_group":true,"date":"d","text":"嗨 alice"}`},
		{name: "direct message", operator: aliceOperator, message: `{"message_id":1,"chat_id":7,"is_group":false,"date":"d","text":"@alice"}`},
		{name: "outgoing group message", operator: aliceOperator, message: `{"message_id":1,"chat_id":-1,"is_group":true,"outgoing":true,"date":"d","text":"@alice"}`},
		{name: "operator without a username", operator: `{"user_id":42,"username":null}`, message: `{"message_id":1,"chat_id":-1,"is_group":true,"date":"d","text":"@alice"}`},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			source := open(t, newFeedServer(t, testCase.operator, `{"messages":[`+testCase.message+`],"next_offset":1}`))
			if _, err := source.Operator(t.Context()); err != nil {
				t.Fatal(err)
			}

			item, err := source.Next(t.Context(), time.Second)

			if err != nil || item.Message == nil || item.Message.MentionsOperator != testCase.want {
				t.Fatalf("item %+v, %v", item.Message, err)
			}
		})
	}
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: feed 失敗與逾時的錯誤種類（go-inbox-capture: Inbox test feed parity）
//	  Given 回 500 的 feed、回應超過閒置上限的 feed、回壞 JSON 的 feed、連不上的位址
//	  When 取操作者或更新
//	  Then 500 與壞 JSON 與連不上是一般失敗；逾時是 StallError
func Test_Feed_FailureKinds(t *testing.T) {
	failing := newFeedServer(t, aliceOperator)
	failing.status = http.StatusInternalServerError
	source := open(t, failing)
	_, operatorErr := source.Operator(t.Context())
	_, statusErr := source.Next(t.Context(), time.Second)

	slow := newFeedServer(t, aliceOperator, `{"messages":[],"next_offset":0}`)
	slow.hold = 3 * time.Second
	_, stallErr := open(t, slow).Next(t.Context(), 100*time.Millisecond)
	var stall *userclient.StallError

	garbage := open(t, newFeedServer(t, aliceOperator, `not json`))
	_, jsonErr := garbage.Next(t.Context(), time.Second)

	dead := newFeedServer(t, aliceOperator)
	deadSource := open(t, dead)
	dead.server.Close()
	_, closedErr := deadSource.Next(t.Context(), time.Second)

	var stalled *userclient.StallError
	if operatorErr == nil || statusErr == nil || errors.As(statusErr, &stalled) || jsonErr == nil || closedErr == nil || errors.As(closedErr, &stalled) {
		t.Fatalf("operator %v, status %v, json %v, closed %v", operatorErr, statusErr, jsonErr, closedErr)
	}
	if !errors.As(stallErr, &stall) {
		t.Fatalf("slow feed error = %v, want a StallError", stallErr)
	}
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: 取消 context 立即結束等待，不當成失敗（go-inbox-capture: Inbox test feed parity）
//	  Given 回應很慢的 feed
//	  When 取更新時 context 被取消
//	  Then 回傳 context 的錯誤
func Test_Feed_NextEndsWithTheContext(t *testing.T) {
	slow := newFeedServer(t, aliceOperator)
	slow.hold = 5 * time.Second
	source := open(t, slow)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)

	_, err := source.Next(ctx, 10*time.Second)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: 建立連線器時記一則含 host 的警告，日誌不含網址其餘部分（go-inbox-capture: Inbox test feed parity）
//	  Given 帶路徑與查詢字串的 feed 網址
//	  When 建立連線器並連線兩次
//	  Then 日誌恰一則警告、含 host、不含路徑與查詢字串
func Test_Feed_LogsOneWarningWithTheHostOnly(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	feed := newFeedServer(t, aliceOperator)
	base := feed.base(t)
	base.RawQuery = "token=hidden-value"

	connect := inbox.NewFeedConnector(base, inbox.FeedOptions{})
	for range 2 {
		source, err := connect(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		source.Close()
	}

	text := logs.String()
	if strings.Count(text, "level=WARN") != 1 || !strings.Contains(text, "127.0.0.1") || strings.Contains(text, "prefix") || strings.Contains(text, "hidden-value") {
		t.Fatalf("log = %q", text)
	}
}

// Feature: 收件匣測試 feed 來源
//
//	Scenario: feed JSON 欄位與契約協定一致（go-inbox-capture: Inbox test feed parity）
//	  Given 契約協定範例中的一則訊息
//	  When 解碼成觀測訊息
//	  Then null 的欄位為 nil，其餘照值
func Test_Feed_DecodesTheProtocolExample(t *testing.T) {
	example := `{"message_id":1,"chat_id":-100777,"is_group":true,"outgoing":false,"from":"同事","date":"2026-11-22T03:00:00+08:00","chat_title":"工作群","thread_id":null,"thread_title":null,"text":"明天開會","media_kind":null,"media_file_name":null,"reply_to":null,"mentions_operator":true,"replies_to_operator":false}`
	source := open(t, newFeedServer(t, aliceOperator, `{"messages":[`+example+`],"next_offset":1}`))

	item, err := source.Next(t.Context(), time.Second)

	var encoded []byte
	if item.Message != nil {
		encoded, _ = json.Marshal(item.Message.ThreadID)
	}
	if err != nil || item.Message == nil || string(encoded) != "null" || item.Message.MediaKind != nil || item.Message.ReplyTo != nil || !item.Message.MentionsOperator {
		t.Fatalf("item %+v, %v", item.Message, err)
	}
}
