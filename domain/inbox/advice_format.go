package inbox

import (
	"fmt"
	"slices"
	"strings"

	"telebrain/domain/entityref"
)

// titleChars is the rune limit of a chat or topic title in a notification.
const titleChars = 160

const (
	noticeTruncatedMarker = " [TRUNCATED]"
	noticeFooter          = "\n\n（直接回覆此訊息以接續討論）"
)

// DisplayTitle is a title with every whitespace run turned into one space, cut at 160 runes. ok is false for a missing
// title and for one that is only whitespace.
func DisplayTitle(title *string) (text string, ok bool) {
	if title == nil {
		return "", false
	}
	text = strings.Join(strings.Fields(*title), " ")
	if text == "" {
		return "", false
	}
	return takeRunes(text, titleChars), true
}

// sourceLabel is the source of an advice: the chat title, followed by " › " and the topic title for a topic. A missing
// title is replaced by the id of the chat or the topic.
func sourceLabel(batch AdviceBatch) string {
	chat, ok := DisplayTitle(batch.SourceChatTitle)
	if !ok {
		chat = fmt.Sprintf("Chat %d（名稱暫時無法取得）", batch.SourceChatID)
	}
	if batch.SourceThreadKey == "" {
		return chat
	}
	topic, ok := DisplayTitle(batch.SourceThreadTitle)
	if !ok {
		topic = fmt.Sprintf("話題 %s（名稱暫時無法取得）", batch.SourceThreadKey)
	}
	return chat + " › " + topic
}

// informationalLabel starts the title of the notification of an advice of kind fyi.
const informationalLabel = "【知會】"

// trackingLabel starts the title of the notification of an advice of kind track.
const trackingLabel = "【追蹤】"

// noticeRun is a piece of a notification in one HTML element; tag is empty for plain text. text is not escaped.
type noticeRun struct{ tag, text string }

var noticeEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// renderNotice is the Telegram HTML of the runs.
func renderNotice(runs []noticeRun) string {
	html := ""
	for _, run := range runs {
		text := noticeEscaper.Replace(run.text)
		if run.tag != "" && text != "" {
			text = "<" + run.tag + ">" + text + "</" + run.tag + ">"
		}
		html += text
	}
	return html
}

// takeNotice is the first limit runes of the displayed text of the runs.
func takeNotice(runs []noticeRun, limit int) []noticeRun {
	taken := make([]noticeRun, 0, len(runs))
	for _, run := range runs {
		run.text = takeRunes(run.text, limit)
		limit -= runeCount(run.text)
		taken = append(taken, run)
	}
	return taken
}

func noticeLength(runs []noticeRun) int {
	length := 0
	for _, run := range runs {
		length += runeCount(run.text)
	}
	return length
}

// noticeSource is the line under the title: the source and the reference of the advice.
func noticeSource(batch AdviceBatch) string {
	return sourceLabel(batch) + " · " + entityref.Format(entityref.Advice, batch.ID)
}

// memoLines are the lines of a memo in a notification: all that saving it would keep.
func memoLines(memo AdviceMemo) string {
	lines := "要記的內容：\n" + memo.Title + "\n" + memo.Content
	if memo.Tag != "" {
		lines += "\n標籤：" + memo.Tag
	}
	if memo.ExpiresAt != "" {
		lines += "\n有效到：" + memo.ExpiresAt
	}
	return lines
}

// noticeBody is the parts of a notification between its source line and its footer, a blank line apart; an empty part is
// left out.
func noticeBody(suggestion AdviceAnalysisResult) []noticeRun {
	var parts []string
	if suggestion.Kind == KindTrack && suggestion.Tracking != nil {
		parts = append(parts, suggestion.Tracking.NoticeLines())
	}
	if !blank(suggestion.NextStep) {
		parts = append(parts, "👉 "+suggestion.NextStep)
	}
	if !blank(suggestion.Summary) {
		parts = append(parts, suggestion.Summary)
	}
	if suggestion.OffersMemo() {
		parts = append(parts, memoLines(*suggestion.Memo))
	}
	if len(suggestion.Questions) > 0 {
		parts = append(parts, "待釐清：\n• "+strings.Join(suggestion.Questions, "\n• "))
	}
	var draft []noticeRun
	if suggestion.ReplyDraft != nil && !blank(*suggestion.ReplyDraft) {
		parts = append(parts, "回覆草稿（點一下複製）：\n")
		draft = append(draft, noticeRun{tag: "pre", text: *suggestion.ReplyDraft})
	}
	return append([]noticeRun{{text: strings.Join(parts, "\n\n")}}, draft...)
}

// FormatInboxAdviceNotification is the home notification of an advice as Telegram HTML, with at most maxLen displayed
// runes. A text that is too long keeps its header and footer and has its body cut and followed by " [TRUNCATED]"; when
// header and footer alone do not fit, the first maxLen runes of the whole text.
func FormatInboxAdviceNotification(batch AdviceBatch, suggestion AdviceAnalysisResult, maxLen int) string {
	label := ""
	switch suggestion.Kind {
	case KindFYI:
		label = informationalLabel
	case KindTrack:
		label = trackingLabel
	}
	heading := suggestion.Heading()
	title, _ := DisplayTitle(&heading)
	header := []noticeRun{{tag: "b", text: label + title}, {text: "\n" + noticeSource(batch) + "\n\n"}}
	body := noticeBody(suggestion)
	footer := noticeRun{text: noticeFooter}

	full := append(slices.Concat(header, body), footer)
	if noticeLength(full) <= maxLen {
		return renderNotice(full)
	}
	marker := noticeRun{text: noticeTruncatedMarker}
	reserved := noticeLength(header) + noticeLength([]noticeRun{marker, footer})
	if reserved > maxLen {
		return renderNotice(takeNotice(full, maxLen))
	}
	return renderNotice(append(slices.Concat(header, takeNotice(body, maxLen-reserved)), marker, footer))
}

// FormatResolvedAdviceNotice is the short home notice of a finished advice as Telegram HTML, with at most maxLen
// displayed runes. It names the advice id and the source, not the advice content.
func FormatResolvedAdviceNotice(batch AdviceBatch, maxLen int) string {
	return renderNotice(takeNotice([]noticeRun{{tag: "b", text: "已結束"}, {text: "：你已在來源聊天處理\n" + noticeSource(batch)}}, maxLen))
}
