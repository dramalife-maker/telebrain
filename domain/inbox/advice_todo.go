package inbox

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"pkg/taipei"
)

// AdviceTodo is the title and content of the todo added from an advice, made of its stored result and answers and of
// origin, the TodoContent of its source message. The content is AdviceContent, or origin alone without a readable
// result. The title is that of the result, or fallbackTitle without a readable result or with a blank one.
func AdviceTodo(resultJSON, answersJSON *string, origin, fallbackTitle string) (title, content string) {
	content, readable := AdviceContent(resultJSON, answersJSON, origin)
	if !readable {
		return fallbackTitle, origin
	}
	var result AdviceAnalysisResult
	// AdviceContent has read it
	_ = json.Unmarshal([]byte(*resultJSON), &result)
	if title = strings.TrimSpace(result.Title); title == "" {
		title = fallbackTitle
	}
	return title, content
}

// AdviceContent is the content a todo keeps of its advice: the summary, next step and questions of the result, each
// question followed by its answer when the answers, a JSON object of question index to text, have one; the empty parts
// are left out and a non-blank origin follows under 原始訊息. It has LF line ends and no surrounding blanks, the form a
// todo stores, so that it can be compared with the stored content. readable is false without a readable result.
func AdviceContent(resultJSON, answersJSON *string, origin string) (content string, readable bool) {
	var result AdviceAnalysisResult
	if resultJSON == nil || json.Unmarshal([]byte(*resultJSON), &result) != nil {
		return "", false
	}
	answers := map[string]string{}
	if answersJSON != nil {
		// answers that cannot be read leave the questions unanswered
		_ = json.Unmarshal([]byte(*answersJSON), &answers)
	}
	var body strings.Builder
	section := func(heading, text string) {
		if text = strings.TrimSpace(text); text != "" {
			body.WriteString(heading + "\n" + text + "\n\n")
		}
	}
	var questions []string
	for index, question := range result.Questions {
		if question = strings.TrimSpace(question); question == "" {
			continue
		}
		if answer := strings.Join(strings.Fields(answers[strconv.Itoa(index)]), " "); answer != "" {
			question += " → " + answer
		}
		questions = append(questions, "- "+question)
	}
	section("摘要", result.Summary)
	section("下一步", result.NextStep)
	section("待釐清", strings.Join(questions, "\n"))
	if origin = strings.TrimSpace(origin); origin != "" {
		body.WriteString("---\n原始訊息\n" + origin)
	}
	return strings.TrimSpace(strings.ReplaceAll(body.String(), "\r\n", "\n")), true
}

const syncStampSuffix = " 依建議更新"

var syncStamp = regexp.MustCompile(`^\d{2}/\d{2} \d{2}:\d{2}` + syncStampSuffix + `\n\n`)

// StampSynced puts the line that tells when the content was rewritten from its advice, in Taiwan time, above it.
func StampSynced(content string, now time.Time) string {
	return fmt.Sprintf("%s%s\n\n%s", taipei.In(now).Format("01/02 15:04"), syncStampSuffix, content)
}

// WithoutSyncStamp is content without the line of StampSynced, when it starts with one.
func WithoutSyncStamp(content string) string {
	return syncStamp.ReplaceAllString(content, "")
}

// RecordOrigin is the TodoContent of a message, with the chat and topic names of the record.
func RecordOrigin(record Record) string {
	thread := "—"
	if record.ThreadTitle != nil {
		thread = *record.ThreadTitle
	}
	return TodoContent(record, ChatTitleOf(record), thread)
}

// ChatTitleOf is the chat name of the record, or its chat id when it has none.
func ChatTitleOf(record Record) string {
	if record.ChatTitle != nil {
		return *record.ChatTitle
	}
	return strconv.FormatInt(record.ChatID, 10)
}
