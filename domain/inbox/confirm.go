package inbox

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	labelLimit   = 150
	excerptLimit = 100
	unknownName  = "未知"
	noThread     = "—"
)

func trimBlank(text string) string { return strings.TrimSpace(text) }

// senderLabel is the sender of a record, or 未知.
func senderLabel(record Record) string {
	if record.From != nil {
		if trimmed := trimBlank(*record.From); trimmed != "" {
			return trimmed
		}
	}
	return unknownName
}

// bodyText is the trimmed text of a record, or "" when it has none.
func bodyText(record Record) string {
	if record.Text == nil {
		return ""
	}
	return trimBlank(*record.Text)
}

// mediaToken stands for the media of a record that has no text.
func mediaToken(media *Media) string {
	if media == nil {
		return "[media]"
	}
	switch media.Kind {
	case "photo":
		return "[photo]"
	case "video":
		return "[video]"
	case "document":
		name := ""
		if media.FileName != nil {
			name = *media.FileName
		}
		return "[document:" + name + "]"
	default:
		return "[media]"
	}
}

func truncateWithEllipsis(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

func excerptOf(record Record) string {
	if text := bodyText(record); text != "" {
		return truncateWithEllipsis(text, excerptLimit)
	}
	return mediaToken(record.Media)
}

// CandidateLabel is "[chat] sender: excerpt": the excerpt is at most 100 characters and the whole label 150.
func CandidateLabel(record Record, chatLabel string) string {
	return labelOf(record, chatLabel, excerptOf(record))
}

// TitledCandidateLabel is CandidateLabel with title in place of the excerpt.
func TitledCandidateLabel(record Record, chatLabel, title string) string {
	return labelOf(record, chatLabel, title)
}

func labelOf(record Record, chatLabel, about string) string {
	label := fmt.Sprintf("[%s] %s: %s", chatLabel, senderLabel(record), about)
	runes := []rune(label)
	if len(runes) <= labelLimit {
		return label
	}
	return string(runes[:labelLimit-1]) + "…"
}

// ThreadLabel names the topic of a record: — outside topics, the title when there is one, else the id.
func ThreadLabel(threadID, threadTitle *string) string {
	if threadID == nil {
		return noThread
	}
	if threadTitle != nil {
		if trimmed := trimBlank(*threadTitle); trimmed != "" {
			return trimmed
		}
	}
	return *threadID
}

// ConfirmHeader is the first line of a confirmation list.
func ConfirmHeader(date, startClock, endClock, timezone string) string {
	return fmt.Sprintf("Inbox 待確認（%s %s–%s %s）", date, startClock, endClock, timezone)
}

// ConfirmEntryText is the numbered entry of a confirmation list.
func ConfirmEntryText(index int, label, threadLabel string) string {
	return fmt.Sprintf("%d. %s\n   話題: %s", index, label, threadLabel)
}

// TodoContent is the fixed multi-line content of the todo made from a record, with its id mark.
func TodoContent(record Record, chatTitle, threadTitle string) string {
	threadLine := "thread: — (null)"
	threadKey := "_"
	if record.ThreadID != nil {
		threadLine = fmt.Sprintf("thread: %s (%s)", threadTitle, *record.ThreadID)
		threadKey = *record.ThreadID
	}
	body := bodyText(record)
	if body == "" {
		body = mediaToken(record.Media)
	}
	return fmt.Sprintf("[inbox] %s (%d)\n%s\nfrom: %s\nmsg: %d\nid: %d:%s:%d\n---\n%s",
		chatTitle, record.ChatID, threadLine, senderLabel(record), record.MessageID, record.ChatID, threadKey, record.MessageID, body)
}

// CandidateTodoTitle is the title of a todo made from a message: title when there is one, else the message of the first
// of chatTitles that names the chat, else 收件匣訊息. A chat title that is only the chat id names nothing.
func CandidateTodoTitle(title *string, chatID int64, chatTitles ...*string) string {
	if named := nonBlank(title); named != nil {
		return *named
	}
	for _, chatTitle := range chatTitles {
		if name := nonBlank(chatTitle); name != nil && *name != strconv.FormatInt(chatID, 10) {
			return *name + " 的訊息"
		}
	}
	return "收件匣訊息"
}
