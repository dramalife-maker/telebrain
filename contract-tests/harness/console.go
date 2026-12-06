package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"telebrain/contract-tests/internal/sse"
)

const eventBufferSize = 256

// Console is a client for the console and settings HTTP APIs of one instance.
type Console struct {
	Base string
}

// Response is a fully read HTTP response.
type Response struct {
	Status int
	Header http.Header
	Body   []byte
}

// DecodeJSON decodes the body into target and fails the test on error.
func (response Response) DecodeJSON(t testing.TB, target any) {
	t.Helper()
	if err := json.Unmarshal(response.Body, target); err != nil {
		t.Fatalf("decode %q: %v", response.Body, err)
	}
}

// DecodeObject decodes the body as a JSON object.
func (response Response) DecodeObject(t testing.TB) map[string]any {
	t.Helper()
	var object map[string]any
	response.DecodeJSON(t, &object)
	return object
}

// RequestOpts overrides the Host header and adds an Origin or Authorization header.
type RequestOpts struct {
	Host          string
	Origin        string
	Authorization string
	// Headers are set as they are.
	Headers map[string]string
}

// Do sends method path with an optional JSON body.
func (console *Console) Do(ctx context.Context, method, path string, body any, opts ...RequestOpts) (Response, error) {
	// 1. 組請求
	var bodyReader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return Response{}, fmt.Errorf("marshal body: %w", err)
		}
		bodyReader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, console.Base+path, bodyReader)
	if err != nil {
		return Response{}, fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for _, opt := range opts {
		if opt.Host != "" {
			request.Host = opt.Host
		}
		if opt.Origin != "" {
			request.Header.Set("Origin", opt.Origin)
		}
		if opt.Authorization != "" {
			request.Header.Set("Authorization", opt.Authorization)
		}
		for name, value := range opt.Headers {
			request.Header.Set(name, value)
		}
	}

	// 2. 送出並讀完回應
	httpResponse, err := http.DefaultClient.Do(request)
	if err != nil {
		return Response{}, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer httpResponse.Body.Close()
	content, err := io.ReadAll(httpResponse.Body)
	if err != nil {
		return Response{}, fmt.Errorf("%s %s: read body: %w", method, path, err)
	}
	return Response{Status: httpResponse.StatusCode, Header: httpResponse.Header, Body: content}, nil
}

// Call is Do that fails the test on transport errors.
func (console *Console) Call(ctx context.Context, t testing.TB, method, path string, body any, opts ...RequestOpts) Response {
	t.Helper()
	response, err := console.Do(ctx, method, path, body, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return response
}

// Expect is Call that also requires a status.
func (console *Console) Expect(ctx context.Context, t testing.TB, wantStatus int, method, path string, body any, opts ...RequestOpts) Response {
	t.Helper()
	response := console.Call(ctx, t, method, path, body, opts...)
	if response.Status != wantStatus {
		t.Fatalf("%s %s: HTTP %d, want %d: %s", method, path, response.Status, wantStatus, response.Body)
	}
	return response
}

// GetStatus returns the decoded GET /api/status body.
func (console *Console) GetStatus(ctx context.Context) (map[string]any, error) {
	response, err := console.Do(ctx, http.MethodGet, "/api/status", nil)
	if err != nil {
		return nil, err
	}
	if response.Status != http.StatusOK {
		return nil, fmt.Errorf("GET /api/status: HTTP %d", response.Status)
	}
	var status map[string]any
	if err := json.Unmarshal(response.Body, &status); err != nil {
		return nil, fmt.Errorf("decode status: %w", err)
	}
	return status, nil
}

// EventStream is an open /api/events stream.
type EventStream struct {
	Header http.Header
	Status int

	events chan sse.Event
	cancel context.CancelFunc
}

// Subscribe opens GET /api/events and reads it in the background until the
// test ends or ctx expires.
func (console *Console) Subscribe(ctx context.Context, t testing.TB) *EventStream {
	t.Helper()
	streamCtx, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(streamCtx, http.MethodGet, console.Base+"/api/events", nil)
	if err != nil {
		cancel()
		t.Fatalf("build events request: %v", err)
	}
	request.Header.Set("Accept", "text/event-stream")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		cancel()
		t.Fatalf("GET /api/events: %v", err)
	}
	stream := &EventStream{
		Header: response.Header,
		Status: response.StatusCode,
		events: make(chan sse.Event, eventBufferSize),
		cancel: cancel,
	}
	go func() {
		defer response.Body.Close()
		defer close(stream.events)
		_ = sse.Read(response.Body, func(event sse.Event) bool {
			select {
			case stream.events <- event:
				return true
			case <-streamCtx.Done():
				return false
			}
		})
	}()
	t.Cleanup(stream.Close)
	return stream
}

// Close ends the stream.
func (stream *EventStream) Close() { stream.cancel() }

// NextName returns the next event name or fails after timeout.
func (stream *EventStream) NextName(t testing.TB, timeout time.Duration) string {
	t.Helper()
	select {
	case event, isOpen := <-stream.events:
		if !isOpen {
			t.Fatal("event stream closed")
		}
		return event.Name
	case <-time.After(timeout):
		t.Fatalf("no event within %s", timeout)
		return ""
	}
}

// WaitName consumes events until one named name arrives.
func (stream *EventStream) WaitName(t testing.TB, name string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var seenNames []string
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			t.Fatalf("event %q not received within %s; saw %s", name, timeout, strings.Join(seenNames, ","))
		}
		select {
		case event, isOpen := <-stream.events:
			if !isOpen {
				t.Fatalf("event stream closed before %q; saw %s", name, strings.Join(seenNames, ","))
			}
			if event.Name == name {
				return
			}
			seenNames = append(seenNames, event.Name)
		case <-time.After(remaining):
		}
	}
}
