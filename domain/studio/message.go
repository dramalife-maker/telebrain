package studio

import (
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits of the conversation and the worker log.
const (
	MaxMessageChars     = 4000
	MaxMessageTasks     = 5
	MaxOwnerToTaskChars = 2000
	MaxLogChars         = 4000
	logCutMark          = "…（截斷）"
	// MessagePage is how many messages one read returns, LogPage how many log lines.
	MessagePage = 50
	LogPage     = 200
)

var (
	// ErrMessage is a message that is blank or longer than MaxMessageChars.
	ErrMessage = errors.New("訊息必須是 1 到 4000 字")
	// ErrMessageTasks is a message card list that is too long or names a task of another studio.
	ErrMessageTasks = errors.New("訊息最多帶 5 件任務，而且只能是這個工作室的任務")
	// ErrOwnerToTask is a message to a task that is blank or longer than MaxOwnerToTaskChars.
	ErrOwnerToTask = errors.New("給任務的話必須是 1 到 2000 字")
)

// MessageRole is who wrote a message of the conversation of a studio.
type MessageRole string

// Roles of a message: the owner, the PM through studio_say, or a line Go writes.
const (
	MessageOwner  MessageRole = "owner"
	MessagePM     MessageRole = "pm"
	MessageSystem MessageRole = "system"
)

// Message is one row of studio_messages. Body is Markdown as written; TaskIDs are the tasks it shows cards of.
type Message struct {
	ID        int64
	StudioID  int64
	Role      MessageRole
	Body      string
	TaskIDs   []int64
	CreatedAt time.Time
}

// CleanMessage returns the body without the spaces around it, or ErrMessage.
func CleanMessage(body string) (string, error) {
	body = strings.TrimSpace(body)
	if length := utf8.RuneCountInString(body); length < 1 || length > MaxMessageChars {
		return "", ErrMessage
	}
	return body, nil
}

// CleanTaskIDs returns the ids in the order given without repeats, or ErrMessageTasks for more than MaxMessageTasks
// or an id that is not positive.
func CleanTaskIDs(ids []int64) ([]int64, error) {
	cleaned := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id < 1 {
			return nil, ErrMessageTasks
		}
		if !slices.Contains(cleaned, id) {
			cleaned = append(cleaned, id)
		}
	}
	if len(cleaned) > MaxMessageTasks {
		return nil, ErrMessageTasks
	}
	return cleaned, nil
}

// CleanOwnerToTask returns what the owner tells a task without the spaces around it, or ErrOwnerToTask.
func CleanOwnerToTask(text string) (string, error) {
	text = strings.TrimSpace(text)
	if length := utf8.RuneCountInString(text); length < 1 || length > MaxOwnerToTaskChars {
		return "", ErrOwnerToTask
	}
	return text, nil
}

// LogKind is what a line of the worker log is.
type LogKind string

// Kinds of a log line: text the worker wrote, a tool it called, or what the owner told it.
const (
	LogText  LogKind = "text"
	LogTool  LogKind = "tool"
	LogOwner LogKind = "owner"
)

// LogEntry is one row of studio_logs. Sub marks a line of a sub-worker; it is read, never stored.
type LogEntry struct {
	ID        int64
	SessionID int64
	Kind      LogKind
	Body      string
	Sub       bool
	CreatedAt time.Time
}

// CutLog is the body cut to MaxLogChars characters with a mark at the end when it was longer; blank is "".
func CutLog(body string) string {
	body = strings.TrimSpace(body)
	runes := []rune(body)
	if len(runes) <= MaxLogChars {
		return body
	}
	mark := []rune(logCutMark)
	return string(runes[:MaxLogChars-len(mark)]) + logCutMark
}
