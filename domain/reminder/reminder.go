// Package reminder is what every system reminder to the owner follows: the reminder hours, the subjects a reminder is
// about, and the four hours in which the heartbeat does not repeat a subject another source reminded.
package reminder

import (
	"context"
	"strconv"
	"strings"
	"time"

	settingsdomain "telebrain/domain/settings"

	"pkg/taipei"
)

// Source is the part of the system a reminder comes from; the values are the ones reminder_notices.source and
// held_notices.source accept.
type Source string

// Sources of system reminders.
const (
	Heartbeat Source = "heartbeat"
	Advice    Source = "advice"
	Digest    Source = "digest"
	AutoAsk   Source = "auto_ask"
	Habits    Source = "habits"
)

// Limits of the delivery.
const (
	// RepeatWithin is how long after another source reminded a subject the heartbeat leaves it out.
	RepeatWithin = 4 * time.Hour
	// RetentionDays is how long the reminder records are kept.
	RetentionDays = 2
)

// AdviceSubject is the subject of an Advice.
func AdviceSubject(id int64) string { return "advice:" + strconv.FormatInt(id, 10) }

// TodoSubject is the subject of a todo.
func TodoSubject(id int64) string { return "todo:" + strconv.FormatInt(id, 10) }

// MessageSubject is the subject of an inbox message: its chat, the key of its topic and its id.
func MessageSubject(chatID int64, threadKey string, messageID int64) string {
	return "message:" + strconv.FormatInt(chatID, 10) + ":" + threadKey + ":" + strconv.FormatInt(messageID, 10)
}

// Open reports whether moment is inside the reminder hours of config: the active hours of the heartbeat in Taiwan time,
// whether or not the heartbeat is enabled. Without active hours, or with ones that cannot be read, every moment is.
func Open(config settingsdomain.Config, moment time.Time) bool {
	hours, hasHours := config.Heartbeat.ActiveWindow()
	return !hasHours || hours.Contains(taipei.In(moment))
}

// Notice is the last time Source reminded Subject.
type Notice struct {
	Subject string
	Source  Source
	At      time.Time
}

// RecentFromOthers is the subjects a source other than source reminded less than RepeatWithin before now.
func RecentFromOthers(notices []Notice, source Source, now time.Time) map[string]bool {
	recent := map[string]bool{}
	for _, notice := range notices {
		if notice.Source != source && now.Sub(notice.At) < RepeatWithin {
			recent[notice.Subject] = true
		}
	}
	return recent
}

// Held is a plain notice kept outside the reminder hours.
type Held struct {
	ID       int64
	Source   Source
	Subjects []string
	Text     string
	// Pause is whether the notice carried the button that pauses automatic asking.
	Pause  bool
	HeldAt time.Time
}

// heldHeader opens the message of the notices held outside the reminder hours.
const heldHeader = "🌙 安靜時段內留著的通知："

// Combined is one message of held notices.
type Combined struct {
	Text  string
	Pause bool
	// IDs and Subjects are those of the notices the message carries.
	IDs      []int64
	Subjects []string
}

// Combine puts the held notices, oldest first, into as few messages of at most limit characters as they fit. The first
// message opens with the header; a message carries the pause button when one of its notices did. A notice longer than a
// message is cut.
func Combine(held []Held, limit int) []Combined {
	var messages []Combined
	current := Combined{Text: heldHeader}
	for _, notice := range held {
		text := notice.Text
		if room := limit - len([]rune(heldHeader)) - 2; len([]rune(text)) > room {
			text = string([]rune(text)[:room])
		}
		if len(current.IDs) > 0 && len([]rune(current.Text))+2+len([]rune(text)) > limit {
			messages = append(messages, current)
			current = Combined{}
		}
		if current.Text == "" {
			current.Text = text
		} else {
			current.Text += "\n\n" + text
		}
		current.Pause = current.Pause || notice.Pause
		current.IDs = append(current.IDs, notice.ID)
		current.Subjects = append(current.Subjects, notice.Subjects...)
	}
	if len(current.IDs) > 0 {
		messages = append(messages, current)
	}
	return messages
}

// Store keeps what was reminded and the notices held outside the reminder hours.
type Store interface {
	// Notices are the records of the reminders at or after since.
	Notices(ctx context.Context, since time.Time) ([]Notice, error)
	// Record stores that source reminded subjects at at; a subject keeps one record per source, the latest.
	Record(ctx context.Context, source Source, subjects []string, at time.Time) error
	// Hold stores a notice to send when the reminder hours open.
	Hold(ctx context.Context, notice Held) error
	// Held are the held notices, oldest first.
	Held(ctx context.Context) ([]Held, error)
	// Release deletes the held notices with the ids.
	Release(ctx context.Context, ids []int64) error
	// Prune deletes the records from before the given time.
	Prune(ctx context.Context, before time.Time) error
}

// subjectSeparator joins the subjects of a held notice in one column.
const subjectSeparator = " "

// JoinSubjects is the stored form of subjects.
func JoinSubjects(subjects []string) string { return strings.Join(subjects, subjectSeparator) }

// SplitSubjects reads the stored form of subjects.
func SplitSubjects(stored string) []string { return strings.Fields(stored) }
