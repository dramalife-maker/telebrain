package studio

import (
	"strings"
	"sync"
	"unicode/utf8"

	"telebrain/domain/agent"
	"telebrain/domain/studio"
)

// flushRunes is the length of buffered text that is written as one output line.
const flushRunes = 400

// logBuffer collects the text a worker or sub-worker writes and hands it to the log writer as output lines: at a tool
// call, at the end of a turn and when flushRunes characters are buffered.
type logBuffer struct {
	manager   *Manager
	sessionID int64

	mutex sync.Mutex
	text  strings.Builder
}

func newLogBuffer(manager *Manager, sessionID int64) *logBuffer {
	return &logBuffer{manager: manager, sessionID: sessionID}
}

// add is the agent.EventSink of the session.
func (buffer *logBuffer) add(event agent.Event) {
	switch event.Kind {
	case agent.EventText:
		buffer.mutex.Lock()
		buffer.text.WriteString(event.Text)
		full := utf8.RuneCountInString(buffer.text.String()) >= flushRunes
		buffer.mutex.Unlock()
		if full {
			buffer.take()
		}
	case agent.EventTool:
		buffer.take()
		title := strings.TrimSpace(event.ToolTitle)
		if title == "" {
			title = strings.TrimSpace(event.ToolKind)
		}
		buffer.write(studio.LogTool, title)
	}
}

// flush hands the buffered text over as one line and returns once every queued line is stored.
func (buffer *logBuffer) flush() {
	buffer.take()
	buffer.manager.logWriter.flush()
}

// take hands the buffered text over as one line.
func (buffer *logBuffer) take() {
	buffer.mutex.Lock()
	text := buffer.text.String()
	buffer.text.Reset()
	buffer.mutex.Unlock()
	buffer.write(studio.LogText, text)
}

func (buffer *logBuffer) write(kind studio.LogKind, body string) {
	body = studio.CutLog(body)
	if body == "" {
		return
	}
	buffer.manager.logWriter.add(studio.LogEntry{SessionID: buffer.sessionID, Kind: kind, Body: body, CreatedAt: buffer.manager.now()})
}
