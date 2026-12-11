package inbox

import (
	"encoding/json"
	"strings"
)

// AdviceTodo is the title and content of the todo added from an advice, made of its stored result and of origin, the
// TodoContent of its source message. The content is the summary, next step and questions of the result, the empty ones
// left out, followed by origin. Without a readable result both are those of a todo made from origin alone; with a blank
// title only the title is.
func AdviceTodo(resultJSON *string, origin string) (title, content string) {
	var result AdviceAnalysisResult
	if resultJSON == nil || json.Unmarshal([]byte(*resultJSON), &result) != nil {
		return TodoTitle(origin), origin
	}
	var body strings.Builder
	section := func(heading, text string) {
		if text = strings.TrimSpace(text); text != "" {
			body.WriteString(heading + "\n" + text + "\n\n")
		}
	}
	var questions []string
	for _, question := range result.Questions {
		if question = strings.TrimSpace(question); question != "" {
			questions = append(questions, "- "+question)
		}
	}
	section("摘要", result.Summary)
	section("下一步", result.NextStep)
	section("待釐清", strings.Join(questions, "\n"))
	body.WriteString("---\n原始訊息\n" + origin)
	if title = strings.TrimSpace(result.Title); title == "" {
		title = TodoTitle(origin)
	}
	return title, body.String()
}
