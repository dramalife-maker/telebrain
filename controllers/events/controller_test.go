package events_test

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	eventsctrl "telebrain/controllers/events"
	"telebrain/controllers/middleware"
	"telebrain/domain/event"
	"telebrain/services/events"

	"github.com/gofiber/fiber/v3"
)

const waitTimeout = 10 * time.Second

// sseEvent is one parsed server-sent event.
type sseEvent struct {
	Name string
	Data string
}

// readEvents parses the response body into events until it ends.
func readEvents(response *http.Response, out chan<- sseEvent) {
	scanner := bufio.NewScanner(response.Body)
	var current sseEvent
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if current.Name != "" || current.Data != "" {
				out <- current
			}
			current = sseEvent{}
		case strings.HasPrefix(line, "event:"):
			current.Name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			current.Data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		}
	}
}

func startServer(t *testing.T, hub *events.Hub) string {
	t.Helper()
	app := fiber.New(fiber.Config{ErrorHandler: middleware.ErrorHandler})
	app.Get("/api/events", eventsctrl.NewController(hub, eventsctrl.WithHeartbeatInterval(100*time.Millisecond)).Get)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(listener, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })
	return "http://" + listener.Addr().String()
}

type openStream struct {
	response *http.Response
	events   chan sseEvent
}

func openEvents(t *testing.T, base string) *openStream {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	stream := &openStream{response: response, events: make(chan sseEvent, 32)}
	if response.StatusCode == http.StatusOK {
		go func() {
			defer close(stream.events)
			readEvents(response, stream.events)
		}()
	}
	return stream
}

func (stream *openStream) next(t *testing.T) sseEvent {
	t.Helper()
	select {
	case received, isOpen := <-stream.events:
		if !isOpen {
			t.Fatal("stream closed")
		}
		return received
	case <-time.After(waitTimeout):
		t.Fatal("no event")
		return sseEvent{}
	}
}

// Feature: 即時事件串流
//
//	Scenario: 串流以 hello 開始，之後依序送出發布的主題（go-todos-mcp-events: Server-sent events parity）
//	  Given 運作中的事件中心與 /api/events
//	  When 訂閱後發布 todos
//	  Then 回應為 text/event-stream，第一個事件是 hello（data 為 {}），接著收到 todos
func Test_Controller_Get_StartsWithHello_ThenTopics(t *testing.T) {
	hub := events.NewHub(events.Options{CoalesceWindow: 20 * time.Millisecond})
	t.Cleanup(hub.Close)
	stream := openEvents(t, startServer(t, hub))

	hello := stream.next(t)
	hub.Publish(event.TopicTodos)
	todos := stream.next(t)

	if contentType := stream.response.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("content type %q", contentType)
	}
	if hello.Name != "hello" || hello.Data != "{}" || todos.Name != "todos" || todos.Data != "{}" {
		t.Fatalf("hello=%+v todos=%+v", hello, todos)
	}
}

// Feature: 即時事件串流
//
//	Scenario: 同時最多 16 條串流，超過回 503（go-todos-mcp-events: Server-sent events parity）
//	  Given 已開啟 16 條串流
//	  When 再開一條，再關掉一條後重試
//	  Then 第 17 條回 503 與 {ok:false,error}；關掉一條後可再開啟
func Test_Controller_Get_Returns503_BeyondLimit(t *testing.T) {
	hub := events.NewHub(events.Options{})
	t.Cleanup(hub.Close)
	base := startServer(t, hub)
	var open []*openStream
	for range events.MaxSubscribers {
		stream := openEvents(t, base)
		stream.next(t)
		open = append(open, stream)
	}

	refused := openEvents(t, base)
	_ = open[0].response.Body.Close()
	deadline := time.Now().Add(waitTimeout)
	var retried *openStream
	for time.Now().Before(deadline) {
		retried = openEvents(t, base)
		if retried.response.StatusCode == http.StatusOK {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if refused.response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("17th stream status = %d, want 503", refused.response.StatusCode)
	}
	if retried.response.StatusCode != http.StatusOK {
		t.Fatalf("stream after a close status = %d, want 200", retried.response.StatusCode)
	}
}
