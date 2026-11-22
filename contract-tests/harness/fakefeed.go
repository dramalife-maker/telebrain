package harness

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"sync"
	"testing"
	"time"
)

// EnvInboxFeed is read by the executable to replace MTProto inbox receive.
const EnvInboxFeed = "TELEBRAIN_INBOX_TEST_FEED_URL"

// ObservedMessage mirrors the Rust ObservedMessage JSON feed fields.
type ObservedMessage struct {
	MessageID         int64   `json:"message_id"`
	ChatID            int64   `json:"chat_id"`
	IsGroup           bool    `json:"is_group"`
	Outgoing          bool    `json:"outgoing"`
	From              *string `json:"from"`
	Date              string  `json:"date"`
	ChatTitle         *string `json:"chat_title"`
	ThreadID          *int32  `json:"thread_id"`
	ThreadTitle       *string `json:"thread_title"`
	Text              *string `json:"text"`
	MediaKind         *string `json:"media_kind"`
	MediaFileName     *string `json:"media_file_name"`
	ReplyTo           *int64  `json:"reply_to"`
	MentionsOperator  bool    `json:"mentions_operator"`
	RepliesToOperator bool    `json:"replies_to_operator"`
}

// FeedOperator is GET /v1/operator JSON.
type FeedOperator struct {
	UserID   int64   `json:"user_id"`
	Username *string `json:"username"`
}

// FakeInboxFeed serves the TELEBRAIN_INBOX_TEST_FEED_URL protocol on loopback.
type FakeInboxFeed struct {
	server   *http.Server
	listener net.Listener

	mutex    sync.Mutex
	operator FeedOperator
	queue    []ObservedMessage
	offset   int64
	polls    int
}

// NewFakeInboxFeed starts the feed and stops it when the test ends.
func NewFakeInboxFeed(t testing.TB) *FakeInboxFeed {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for fake inbox feed: %v", err)
	}
	feed := &FakeInboxFeed{
		listener: listener,
		operator: FeedOperator{UserID: 42},
	}
	username := "alice"
	feed.operator.Username = &username
	feed.server = &http.Server{Handler: http.HandlerFunc(feed.serveHTTP), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = feed.server.Serve(listener) }()
	t.Cleanup(feed.Close)
	return feed
}

// URL is the feed base URL (trailing slash) for TELEBRAIN_INBOX_TEST_FEED_URL.
func (feed *FakeInboxFeed) URL() string {
	return "http://" + feed.listener.Addr().String() + "/"
}

// Close stops the server.
func (feed *FakeInboxFeed) Close() {
	_ = feed.server.Close()
}

// SetOperator replaces the identity returned by GET /v1/operator.
func (feed *FakeInboxFeed) SetOperator(userID int64, username string) {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	feed.operator = FeedOperator{UserID: userID}
	if username != "" {
		u := username
		feed.operator.Username = &u
	}
}

// Push enqueues messages for the next updates poll (FIFO).
func (feed *FakeInboxFeed) Push(messages ...ObservedMessage) {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	feed.queue = append(feed.queue, messages...)
}

// PollCount is how many /v1/updates calls have arrived.
func (feed *FakeInboxFeed) PollCount() int {
	feed.mutex.Lock()
	defer feed.mutex.Unlock()
	return feed.polls
}

func (feed *FakeInboxFeed) serveHTTP(writer http.ResponseWriter, request *http.Request) {
	switch request.URL.Path {
	case "/v1/operator":
		feed.mutex.Lock()
		op := feed.operator
		feed.mutex.Unlock()
		writeJSON(writer, op)
	case "/v1/updates":
		feed.serveUpdates(writer, request)
	default:
		http.NotFound(writer, request)
	}
}

func (feed *FakeInboxFeed) serveUpdates(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	timeoutSecs, _ := strconv.ParseInt(query.Get("timeout"), 10, 64)
	feed.mutex.Lock()
	feed.polls++
	batch := append([]ObservedMessage(nil), feed.queue...)
	feed.queue = nil
	next := feed.offset + int64(len(batch))
	feed.offset = next
	feed.mutex.Unlock()

	if len(batch) == 0 && timeoutSecs > 0 {
		wait := time.Duration(timeoutSecs) * time.Second
		if wait > 200*time.Millisecond {
			wait = 200 * time.Millisecond
		}
		time.Sleep(wait)
		feed.mutex.Lock()
		batch = append([]ObservedMessage(nil), feed.queue...)
		feed.queue = nil
		next = feed.offset + int64(len(batch))
		feed.offset = next
		feed.mutex.Unlock()
	}
	writeJSON(writer, map[string]any{
		"messages":    batch,
		"next_offset": next,
	})
}

func writeJSON(writer http.ResponseWriter, value any) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(value)
}

// ObservedText builds a minimal inbound text ObservedMessage.
func ObservedText(messageID, chatID int64, isGroup bool, text string, mentions bool) ObservedMessage {
	from := "同事"
	title := "工作群"
	date := "2026-11-22T03:00:00+08:00"
	msg := ObservedMessage{
		MessageID: messageID, ChatID: chatID, IsGroup: isGroup,
		From: &from, Date: date, Text: &text, MentionsOperator: mentions,
	}
	if isGroup {
		msg.ChatTitle = &title
	}
	return msg
}

// PtrString returns a pointer to s.
func PtrString(s string) *string { return &s }

// PtrInt32 returns a pointer to v.
func PtrInt32(v int32) *int32 { return &v }

// PtrInt64 returns a pointer to v.
func PtrInt64(v int64) *int64 { return &v }
