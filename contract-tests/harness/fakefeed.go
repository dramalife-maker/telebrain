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
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-request.Context().Done():
			writeJSON(writer, map[string]any{"messages": []ObservedMessage{}, "next_offset": next})
			return
		case <-timer.C:
		}
		feed.mutex.Lock()
		batch = append([]ObservedMessage(nil), feed.queue...)
		feed.queue = nil
		next = feed.offset + int64(len(batch))
		feed.offset = next
		feed.mutex.Unlock()
	}
	if batch == nil {
		batch = []ObservedMessage{}
	}
	writeJSON(writer, map[string]any{
		"messages":    batch,
		"next_offset": next,
	})
}

func writeJSON(writer http.ResponseWriter, value any) {
	payload, err := json.Marshal(value)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	_, _ = writer.Write(payload)
}

// ObservedText builds a minimal inbound text ObservedMessage.
// Date is ObservedMessageTime(now); pair with DigestTimesForForceWindow so the
// forced digest window always includes the message regardless of wall-clock hour.
func ObservedText(messageID, chatID int64, isGroup bool, text string, mentions bool) ObservedMessage {
	from := "同事"
	title := "工作群"
	date := ObservedMessageTime(time.Now()).Format(time.RFC3339)
	msg := ObservedMessage{
		MessageID: messageID, ChatID: chatID, IsGroup: isGroup,
		From: &from, Date: date, Text: &text, MentionsOperator: mentions,
	}
	if isGroup {
		msg.ChatTitle = &title
	}
	return msg
}

// ObservedOutgoing builds an operator outbound text ObservedMessage.
func ObservedOutgoing(messageID, chatID int64, isGroup bool, text string) ObservedMessage {
	msg := ObservedText(messageID, chatID, isGroup, text, false)
	msg.Outgoing = true
	from := "alice"
	msg.From = &from
	return msg
}

// PtrString returns a pointer to s.
func PtrString(s string) *string { return &s }

// PtrInt32 returns a pointer to v.
func PtrInt32(v int32) *int32 { return &v }

// PtrInt64 returns a pointer to v.
func PtrInt64(v int64) *int64 { return &v }
