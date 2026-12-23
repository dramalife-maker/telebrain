package studio

import (
	"errors"
	"fmt"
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
	MaxPMQuestionChars  = 500
	MaxQuotedOwner      = 3
	// MaxCopiedChars is the longest owner message copied from the main conversation: the longest Telegram message.
	MaxCopiedChars = 4096
	// MaxHandoverChars is the longest text of the coordinator in a handover.
	MaxHandoverChars = 2000
	MaxLogChars      = 4000
	// MaxLogLines is how many output lines a task keeps; older lines are dropped.
	MaxLogLines = 2000
	logCutMark  = "…（截斷）"
	// MessagePage is how many messages one read returns, LogPage how many log lines.
	MessagePage = 50
	LogPage     = 200
)

var (
	// ErrMessage is a message that is blank or longer than MaxMessageChars.
	ErrMessage = fmt.Errorf("訊息必須是 1 到 %d 字", MaxMessageChars)
	// ErrMessageTasks is a message card list that is too long or names a task of another studio.
	ErrMessageTasks = errors.New("訊息最多帶 5 件任務，而且只能是這個工作室的任務")
	// ErrOwnerToTask is a message to a task that is blank or longer than MaxOwnerToTaskChars.
	ErrOwnerToTask = fmt.Errorf("給任務的話必須是 1 到 %d 字", MaxOwnerToTaskChars)
	// ErrPMQuestion is a question to the PM that is blank or longer than MaxPMQuestionChars.
	ErrPMQuestion = fmt.Errorf("問 PM 的問題必須是 1 到 %d 字", MaxPMQuestionChars)
	// ErrQuotedOwner is a list of quoted owner messages that is too long or names a message that is not the owner's
	// in this studio.
	ErrQuotedOwner = fmt.Errorf("最多附 %d 則擁有者訊息，而且只能是這個工作室對話裡擁有者的訊息", MaxQuotedOwner)
	// ErrHandoverText is a coordinator text of a handover that is longer than MaxHandoverChars.
	ErrHandoverText = fmt.Errorf("協調者的話最多 %d 字", MaxHandoverChars)
)

// MessageRole is who wrote a message of the conversation of a studio.
type MessageRole string

// Roles of a message: the owner, the PM through studio_say, a line Go writes, or a handover of the coordinator.
const (
	MessageOwner       MessageRole = "owner"
	MessagePM          MessageRole = "pm"
	MessageSystem      MessageRole = "system"
	MessageCoordinator MessageRole = "coordinator"
)

// Message is one row of studio_messages. Body is Markdown as written; TaskIDs are the tasks it is about, shown as task
// labels. HomeMessageID is the main-conversation message an owner message was copied from, nil for one written in the
// studio. SaidAt is when the owner said it: the time of the main-conversation message for a copy, CreatedAt otherwise.
// Quoted are the copied owner messages a coordinator handover passed on.
type Message struct {
	ID            int64
	StudioID      int64
	Role          MessageRole
	Body          string
	TaskIDs       []int64
	HomeMessageID *int64
	Quoted        []int64
	SaidAt        time.Time
	CreatedAt     time.Time
}

// Said is when the owner said the message: SaidAt, or CreatedAt when SaidAt is not set.
func (message Message) Said() time.Time {
	if message.SaidAt.IsZero() {
		return message.CreatedAt
	}
	return message.SaidAt
}

// CleanHandoverText returns the coordinator's text of a handover without the spaces around it, or ErrHandoverText;
// it may be empty.
func CleanHandoverText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxHandoverChars {
		return "", ErrHandoverText
	}
	return text, nil
}

// EmptyHandover is the body of a handover whose coordinator added nothing.
const EmptyHandover = "（沒有補充）"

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

// CleanPMQuestion returns a worker's question to the PM without the spaces around it, or ErrPMQuestion.
func CleanPMQuestion(text string) (string, error) {
	text = strings.TrimSpace(text)
	if length := utf8.RuneCountInString(text); length < 1 || length > MaxPMQuestionChars {
		return "", ErrPMQuestion
	}
	return text, nil
}

// CleanQuotedOwner returns the ids in the order given without repeats, or ErrQuotedOwner for more than
// MaxQuotedOwner or an id that is not positive.
func CleanQuotedOwner(ids []int64) ([]int64, error) {
	cleaned := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id < 1 {
			return nil, ErrQuotedOwner
		}
		if !slices.Contains(cleaned, id) {
			cleaned = append(cleaned, id)
		}
	}
	if len(cleaned) > MaxQuotedOwner {
		return nil, ErrQuotedOwner
	}
	return cleaned, nil
}

// PMItem is a prompt that waits for the PM of a studio, kept so a restart loses none. DoneTask marks the end of a
// task's worker and ReminderTask the reminder for a task's report; 0 for neither. SourceMessageID is the message of
// the conversation the prompt carries (an owner message or a coordinator handover), 0 for none; Handover marks a
// handover of the coordinator, whose outcome goes back to the coordinator.
type PMItem struct {
	ID              int64
	StudioID        int64
	Body            string
	DoneTask        int64
	ReminderTask    int64
	SourceMessageID int64
	Handover        bool
	CreatedAt       time.Time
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
