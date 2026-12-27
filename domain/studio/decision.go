package studio

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"telebrain/domain/untrusted"
)

// ErrDecisionHandled is a decision that was answered, replaced by a newer question, or whose task ended.
var ErrDecisionHandled = errors.New("這項決定已經處理過了")

// Decision is the open question of a task that waits for the owner.
type Decision struct {
	// ID is the id of the asked event of the question; a resumed task keeps it.
	ID         int64
	StudioName string
	Task       Task
	AskedAt    time.Time
}

// AnswerDraft is an answer to the open question of a task.
type AnswerDraft struct {
	TaskID int64
	// DecisionID is the only question the answer is for; 0 is whichever the task waits on.
	DecisionID int64
	// Choice is the number of the chosen option counted from 0, nil for an answer in words.
	Choice *int
	// Summary is the summary of the answered event.
	Summary string
}

// DecisionAnswer is what the owner decided: an option counted from 0, or, with a nil Option, words.
type DecisionAnswer struct {
	Option *int
	Text   string
}

// Limits of the notice of the waiting decisions.
const maxNoticeDecisions = 5

// Texts of the notice of the waiting decisions.
const (
	noticeNoneWaits = "目前沒有工作室的決定在等你"
	noticeConsole   = "到控制台的「工作室」處理"
	noticeOpen      = "去 Mini App 處理"
)

// NoticeButton is the button of the notice, which opens URL as a Mini App.
type NoticeButton struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// NoticeView is what the notice of the waiting decisions shows; a nil Button is none.
type NoticeView struct {
	Text   string        `json:"text"`
	Button *NoticeButton `json:"button,omitempty"`
}

// Equal reports whether both show the same.
func (view NoticeView) Equal(other NoticeView) bool {
	if view.Text != other.Text || (view.Button == nil) != (other.Button == nil) {
		return false
	}
	return view.Button == nil || *view.Button == *other.Button
}

// DecisionView is the notice of the waiting decisions, the one asked first at the top. miniAppURL is the address of the
// Mini App; without one the notice has no button and names the control panel instead.
func DecisionView(decisions []Decision, miniAppURL string) NoticeView {
	count := len(decisions)
	if count == 0 {
		return NoticeView{Text: noticeNoneWaits}
	}
	lines := []string{fmt.Sprintf("工作室有 %d 項決定在等你", count)}
	for _, decision := range decisions[:min(count, maxNoticeDecisions)] {
		lines = append(lines, noticeLine(decision.StudioName)+"："+noticeLine(decision.Task.Question))
	}
	if count > maxNoticeDecisions {
		lines = append(lines, fmt.Sprintf("還有 %d 項", count-maxNoticeDecisions))
	}
	if miniAppURL == "" {
		return NoticeView{Text: strings.Join(append(lines, noticeConsole), "\n")}
	}
	button := NoticeButton{Label: noticeOpen, URL: fmt.Sprintf("%s?open=studio/%d", miniAppURL, decisions[0].ID)}
	if count > 1 {
		button = NoticeButton{Label: fmt.Sprintf("%s（%d 項）", noticeOpen, count), URL: miniAppURL + "?open=studio"}
	}
	return NoticeView{Text: strings.Join(lines, "\n"), Button: &button}
}

// noticeLine is text sanitized and on one line.
func noticeLine(text string) string {
	return strings.Join(strings.Fields(untrusted.Sanitize(text)), " ")
}

// DecisionNotice is the message in Telegram that shows the waiting decisions.
type DecisionNotice struct {
	ChatID    int64
	MessageID int64
	// Shown is what the message was last made to show.
	Shown  NoticeView
	SentAt time.Time
}

// DecisionNoticeStore remembers the one notice across restarts.
type DecisionNoticeStore interface {
	// Notice is the stored notice; false when there is none.
	Notice(ctx context.Context) (DecisionNotice, bool, error)
	// SaveNotice stores notice in place of the one before.
	SaveNotice(ctx context.Context, notice DecisionNotice) error
	// ClearNotice forgets the notice; without one it does nothing.
	ClearNotice(ctx context.Context) error
}
