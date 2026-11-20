// Package sse parses text/event-stream bodies.
package sse

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

const (
	scannerInitialBytes = 64 * 1024
	scannerMaxBytes     = 8 * 1024 * 1024
)

// Event is one SSE event; Name is empty for the default "message" event.
type Event struct {
	Name string
	Data string
}

// Read parses reader and calls handleEvent for every complete event. It
// returns when handleEvent returns false, reader ends, or reader fails.
// Comment lines are skipped.
func Read(reader io.Reader, handleEvent func(Event) bool) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, scannerInitialBytes), scannerMaxBytes)

	var pending Event
	var dataLines []string
	hasPending := false

	// flushPending 送出累積的事件；回傳 false 表示呼叫端要求停止。
	flushPending := func() bool {
		if !hasPending {
			return true
		}
		pending.Data = strings.Join(dataLines, "\n")
		completed := pending
		pending, dataLines, hasPending = Event{}, nil, false
		return handleEvent(completed)
	}

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		switch {
		case line == "":
			if !flushPending() {
				return nil
			}
		case strings.HasPrefix(line, ":"):
		default:
			field, value, _ := strings.Cut(line, ":")
			value = strings.TrimPrefix(value, " ")
			switch field {
			case "event":
				pending.Name, hasPending = value, true
			case "data":
				dataLines, hasPending = append(dataLines, value), true
			default:
				hasPending = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan event stream: %w", err)
	}
	flushPending()
	return nil
}
