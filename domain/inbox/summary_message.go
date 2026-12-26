package inbox

import (
	"strings"
	"time"
	"unicode/utf16"

	"telebrain/domain/untrusted"

	"pkg/taipei"
)

// SummarySection is the content summary of one group topic in a digest: the lines under its titles.
type SummarySection struct {
	ChatTitle string
	// ThreadTitle is nil outside a forum topic.
	ThreadTitle *string
	Lines       []string
}

// SummaryMessages are the plain texts that tell the content summaries of a digest over start to end, each at most limit
// UTF-16 units: a first line with the period, then the titles of each section and its lines. A new text starts only
// between two sections; a section that is longer than a whole text is cut. Sections without lines are left out, and
// nothing is returned when none is left.
func SummaryMessages(start, end time.Time, sections []SummarySection, limit int) []string {
	start, end = taipei.In(start), taipei.In(end)
	var messages []string
	text := "群組摘要 " + start.Format("01-02 15:04") + "–" + end.Format("15:04")
	isEmpty := true
	for _, section := range sections {
		if len(section.Lines) == 0 {
			continue
		}
		block := section.block()
		if !isEmpty && textUnits(text)+textUnits("\n\n")+textUnits(block) > limit {
			messages = append(messages, text)
			text, isEmpty = "", true
		}
		if text != "" {
			text += "\n\n"
		}
		text += block
		text, isEmpty = cutUnits(text, limit), false
	}
	if isEmpty {
		return nil
	}
	return append(messages, text)
}

// block is the title line of a section and its lines.
func (section SummarySection) block() string {
	title := untrusted.Sanitize(section.ChatTitle)
	if section.ThreadTitle != nil {
		title += "／" + untrusted.Sanitize(*section.ThreadTitle)
	}
	return "【" + title + "】\n・" + strings.Join(section.Lines, "\n・")
}

func textUnits(text string) int { return len(utf16.Encode([]rune(text))) }

// cutUnits is text, cut and ending in … when it is longer than limit.
func cutUnits(text string, limit int) string {
	units := textUnits(text)
	if units <= limit {
		return text
	}
	runes := []rune(text)
	for units > limit-1 {
		last := runes[len(runes)-1]
		runes = runes[:len(runes)-1]
		units -= utf16.RuneLen(last)
	}
	return string(runes) + "…"
}
