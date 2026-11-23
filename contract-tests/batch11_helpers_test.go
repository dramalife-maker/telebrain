package contracttests

import (
	"encoding/json"
	"net"
	"testing"
)

// calendarToday returns the calendar API's today field.
func calendarToday(t *testing.T, body map[string]any) string {
	t.Helper()
	return readString(t, body, "today")
}

func calendarItems(t *testing.T, body map[string]any) []map[string]any {
	t.Helper()
	raw := readList(t, body, "items")
	items := make([]map[string]any, 0, len(raw))
	for _, element := range raw {
		item, ok := element.(map[string]any)
		if !ok {
			t.Fatalf("calendar item not object: %v", element)
		}
		items = append(items, item)
	}
	return items
}

func findCalendarItem(items []map[string]any, kind, title string) map[string]any {
	for _, item := range items {
		if item["kind"] == kind && item["title"] == title {
			return item
		}
	}
	return nil
}

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}

func holdLoopbackPort(t *testing.T) (port int, closeFn func()) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener.Addr().(*net.TCPAddr).Port, func() { _ = listener.Close() }
}

func draftStaticJSON(title, prompt, cron, chatID string) string {
	payload, _ := json.Marshal(map[string]any{
		"title": title, "kind": "static", "prompt": prompt,
		"is_recurring": true, "cron": cron, "sphere": "work",
		"chat_id": chatID, "agent_type": nil, "project": nil,
	})
	return string(payload)
}
