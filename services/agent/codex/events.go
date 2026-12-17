package codex

import (
	"encoding/json"
	"strings"

	domain "telebrain/domain/agent"
)

// stdinNotice is printed by codex to standard error when it is not given input; it is not an error.
const stdinNotice = "Reading additional input from stdin..."

// jsonlEvent is the part of a codex exec --json line that the backend reads.
type jsonlEvent struct {
	Type     string     `json:"type"`
	ThreadID string     `json:"thread_id"`
	Message  string     `json:"message"`
	Item     *jsonlItem `json:"item"`
	Error    *struct {
		Message string `json:"message"`
	} `json:"error"`
	// Usage is the token counts of a turn.completed; InputTokens includes the cached ones.
	Usage *struct {
		InputTokens       *int64 `json:"input_tokens"`
		CachedInputTokens *int64 `json:"cached_input_tokens"`
		OutputTokens      *int64 `json:"output_tokens"`
	} `json:"usage"`
}

type jsonlItem struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Text    string `json:"text"`
	Command string `json:"command"`
	Server  string `json:"server"`
	Tool    string `json:"tool"`
	Query   string `json:"query"`
	Changes []struct {
		Path string `json:"path"`
	} `json:"changes"`
}

// turn converts the lines of one codex process into agent events and remembers how the turn ended.
type turn struct {
	emit        domain.EventSink
	setThreadID func(string)

	seen          map[string]bool
	messages      int
	completed     bool
	usage         *domain.Usage
	failure       string
	streamedError string
}

func newTurn(emit domain.EventSink, setThreadID func(string)) *turn {
	if emit == nil {
		emit = func(domain.Event) {}
	}
	return &turn{emit: emit, setThreadID: setThreadID, seen: map[string]bool{}}
}

// handle converts one output line; lines that are not JSON and events of unknown type are ignored.
func (current *turn) handle(line []byte) {
	var event jsonlEvent
	if json.Unmarshal(line, &event) != nil {
		return
	}
	switch event.Type {
	case "thread.started":
		current.setThreadID(event.ThreadID)
	case "turn.completed":
		current.completed = true
		if usage := event.Usage; usage != nil {
			current.usage = &domain.Usage{InputTokens: usage.InputTokens, OutputTokens: usage.OutputTokens, CacheReadTokens: usage.CachedInputTokens, InputIncludesCache: true}
		}
	case "turn.failed":
		if event.Error != nil {
			current.failure = event.Error.Message
		}
	case "error":
		current.streamedError = event.Message
	case "item.started", "item.updated", "item.completed":
		if event.Item != nil {
			current.handleItem(event.Type == "item.completed", event.Item)
		}
	}
}

func (current *turn) handleItem(isCompleted bool, item *jsonlItem) {
	switch item.Type {
	case "agent_message":
		if !isCompleted {
			return
		}
		text := item.Text
		if current.messages > 0 {
			text = "\n\n" + text
		}
		current.messages++
		current.emit(domain.Event{Kind: domain.EventText, Text: text})
	case "reasoning":
		if current.firstSight(item.ID) {
			current.emit(domain.Event{Kind: domain.EventThought})
		}
	case "command_execution":
		current.emitTool(item.ID, "execute", item.Command)
	case "file_change":
		paths := make([]string, 0, len(item.Changes))
		for _, change := range item.Changes {
			paths = append(paths, change.Path)
		}
		current.emitTool(item.ID, "edit", "file_change: "+strings.Join(paths, ", "))
	case "mcp_tool_call":
		current.emitTool(item.ID, "other", "mcp__"+item.Server+"__"+item.Tool)
	case "web_search":
		current.emitTool(item.ID, "fetch", "web_search: "+item.Query)
	}
}

// firstSight is true the first time an item id is seen; an item without an id is always new.
func (current *turn) firstSight(id string) bool {
	if id == "" {
		return true
	}
	if current.seen[id] {
		return false
	}
	current.seen[id] = true
	return true
}

func (current *turn) emitTool(id, kind, title string) {
	if current.firstSight(id) {
		current.emit(domain.Event{Kind: domain.EventTool, ToolKind: kind, ToolTitle: title})
	}
}

// errorText is why a turn that did not complete failed: the codex failure, the streamed error, the standard error
// text without the stdin notice, or a fixed sentence.
func (current *turn) errorText(stderr string) string {
	for _, text := range []string{current.failure, current.streamedError, withoutStdinNotice(stderr)} {
		if strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return missingCompletion
}

func withoutStdinNotice(stderr string) string {
	var kept []string
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.Contains(line, stdinNotice) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}
