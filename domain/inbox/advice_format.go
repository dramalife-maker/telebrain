package inbox

import (
	"fmt"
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

// informationalLabel starts the notification of an advice of kind fyi.
const informationalLabel = "【知會】"

// trackingLabel starts the notification of an advice of kind track.
const trackingLabel = "【追蹤】"

// FormatInboxAdviceNotification is the home notification of an advice, at most maxLen runes. A text that is too long
// keeps its header and footer and has its body cut and followed by " [TRUNCATED]"; when header and footer alone do not
// fit, the first maxLen runes of the whole text.
func FormatInboxAdviceNotification(batch AdviceBatch, suggestion AdviceAnalysisResult, maxLen int) string {
	var questions string
	if len(suggestion.Questions) > 0 {
		lines := make([]string, len(suggestion.Questions))
		for index, question := range suggestion.Questions {
			lines[index] = "• " + question
		}
		questions = "\n待釐清問題：\n" + strings.Join(lines, "\n")
	}
	var draft string
	if suggestion.ReplyDraft != nil && !blank(*suggestion.ReplyDraft) {
		draft = "\n\n回覆草稿：\n" + *suggestion.ReplyDraft
	}

	first := fmt.Sprintf("💡 [Inbox 建議 %s]", entityref.Format(entityref.Advice, batch.ID))
	heading := suggestion.Heading()
	if title, ok := DisplayTitle(&heading); ok {
		first += " " + title
	}
	header := fmt.Sprintf("%s\n來源：%s\n\n", first, sourceLabel(batch))
	tracking := ""
	switch suggestion.Kind {
	case KindFYI:
		header = informationalLabel + header
	case KindTrack:
		header = trackingLabel + header
		if suggestion.Tracking != nil {
			tracking = suggestion.Tracking.NoticeLines()
		}
	}
	nextStep := ""
	if !blank(suggestion.NextStep) {
		nextStep = "\n\n下一步建議：" + suggestion.NextStep
	}
	body := "摘要：" + suggestion.Summary + tracking + nextStep + questions + draft
	full := header + body + noticeFooter
	if runeCount(full) <= maxLen {
		return full
	}
	reserved := runeCount(header) + runeCount(noticeTruncatedMarker) + runeCount(noticeFooter)
	if reserved > maxLen {
		return takeRunes(full, maxLen)
	}
	return header + takeRunes(body, maxLen-reserved) + noticeTruncatedMarker + noticeFooter
}

// FormatResolvedAdviceNotice is the short home notice of a finished advice, at most maxLen runes. It names the advice id
// and the source, not the advice content.
func FormatResolvedAdviceNotice(batch AdviceBatch, maxLen int) string {
	text := fmt.Sprintf("💡 [Inbox 建議 %s]\n來源：%s\n\n這則建議已結束，因為你已在來源聊天處理。", entityref.Format(entityref.Advice, batch.ID), sourceLabel(batch))
	return takeRunes(text, maxLen)
}
