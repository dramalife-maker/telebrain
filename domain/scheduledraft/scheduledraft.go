// Package scheduledraft turns one sentence of the operator into the fields of a schedule: the prompt an agent is given
// and how its answer is read. Nothing here stores a schedule.
package scheduledraft

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ChatLabel is an allowed chat with the label the settings give it.
type ChatLabel struct {
	ID    string
	Label string
}

// Context is what the agent is told about the installation.
type Context struct {
	// LocalNow is the current local time as YYYY-MM-DD HH:MM.
	LocalNow     string
	Timezone     string
	AllowedChats []ChatLabel
	HomeChatID   string
	HomeThreadID *string
	Agents       []string
	BrainAgent   string
}

// Draft is the schedule an agent proposed, as it wrote it.
type Draft struct {
	Title       string
	Kind        string
	Prompt      string
	IsRecurring bool
	Cron        string
	Sphere      string
	ChatID      string
	AgentType   *string
}

// BuildPrompt is the prompt that asks the agent for one schedule.
func BuildPrompt(sentence string, context Context) string {
	chats := make([]string, 0, len(context.AllowedChats))
	for _, chat := range context.AllowedChats {
		chats = append(chats, chat.ID+": "+chat.Label)
	}
	thread := "null"
	if context.HomeThreadID != nil {
		thread = *context.HomeThreadID
	}
	return fmt.Sprintf("請將使用者描述整理成一個排程，只輸出單一 JSON 物件。無法整理時只輸出 {\"error\":\"原因\"}。\n"+
		"目前本地時間：%s\n時區：%s\n允許聊天（id: label）：\n%s\n主場 chat：%s\n主場 thread：%s\n啟用 agent：%s\n大腦 agent：%s\n"+
		"未指名聊天時用主場；agent 未指名時用大腦 agent；sphere 不明時用 personal。static 的 prompt 是要傳送的文字，agent 的 prompt 是交給 agent 的指令。"+
		"agent 的指令會在之後執行，那時沒有這段對話，也沒有人可以問：寫成完整的指令，說清楚要做什麼、看哪裡、結果要送什麼，不要用「那個」「剛才說的」這類要靠對話才懂的字。\n"+
		"重複的排程：is_recurring 為 true，cron 填五欄式。一次性的排程：is_recurring 為 false，cron 欄位填本地時間 YYYY-MM-DD HH:MM。\n"+
		"輸出格式（重複）：{\"title\":\"…\",\"kind\":\"static|agent\",\"prompt\":\"…\",\"is_recurring\":true,\"cron\":\"0 9 * * 1\",\"sphere\":\"personal|work\",\"chat_id\":\"…\",\"agent_type\":null}\n"+
		"輸出格式（一次性）：{\"title\":\"…\",\"kind\":\"static|agent\",\"prompt\":\"…\",\"is_recurring\":false,\"cron\":\"YYYY-MM-DD HH:MM\",\"sphere\":\"personal|work\",\"chat_id\":\"…\",\"agent_type\":null}\n"+
		"使用者描述：\n%s",
		context.LocalNow, context.Timezone, strings.Join(chats, "\n"), context.HomeChatID, thread,
		strings.Join(context.Agents, ", "), context.BrainAgent, sentence)
}

// DeclinedError is an answer that is no schedule: the agent said it could not make one, or its answer lacks a field.
type DeclinedError struct{ Reason string }

// Error implements error.
func (err *DeclinedError) Error() string { return err.Reason }

// Parse reads the answer of the agent: the first JSON object in the text that decodes. An answer of {"error": reason}
// and one that lacks a field or has one of the wrong type is a *DeclinedError.
func Parse(text string) (Draft, error) {
	value, err := firstJSONObject(text)
	if err != nil {
		return Draft{}, &DeclinedError{Reason: err.Error()}
	}
	if reason, isText := value["error"].(string); isText {
		return Draft{}, &DeclinedError{Reason: reason}
	}
	required := func(key string) (string, error) {
		text, isText := value[key].(string)
		if !isText {
			return "", &DeclinedError{Reason: "缺少欄位 " + key}
		}
		return text, nil
	}
	var draft Draft
	for _, field := range []struct {
		key    string
		target *string
	}{{"title", &draft.Title}, {"kind", &draft.Kind}, {"prompt", &draft.Prompt}, {"cron", &draft.Cron}, {"sphere", &draft.Sphere}, {"chat_id", &draft.ChatID}} {
		got, err := required(field.key)
		if err != nil {
			return Draft{}, err
		}
		*field.target = got
	}
	agentType, present := value["agent_type"]
	if !present {
		return Draft{}, &DeclinedError{Reason: "缺少欄位 agent_type"}
	}
	if _, isText := agentType.(string); agentType != nil && !isText {
		return Draft{}, &DeclinedError{Reason: "欄位 agent_type 格式錯誤"}
	}
	recurring, isFlag := value["is_recurring"].(bool)
	if !isFlag {
		return Draft{}, &DeclinedError{Reason: "缺少欄位 is_recurring"}
	}
	draft.IsRecurring = recurring
	draft.AgentType = optionalText(agentType)
	return draft, nil
}

func optionalText(value any) *string {
	if text, isText := value.(string); isText {
		return &text
	}
	return nil
}

// firstJSONObject finds the first balanced {...} of text that is a JSON object; braces inside strings do not count.
func firstJSONObject(text string) (map[string]any, error) {
	sawObject := false
	for start := 0; start < len(text); start++ {
		if text[start] != '{' {
			continue
		}
		end := closingBrace(text, start)
		if end < 0 {
			continue
		}
		sawObject = true
		var value map[string]any
		if json.Unmarshal([]byte(text[start:end+1]), &value) == nil {
			return value, nil
		}
	}
	if sawObject {
		return nil, fmt.Errorf("輸出沒有可解析的 JSON 物件")
	}
	return nil, fmt.Errorf("輸出沒有完整 JSON 物件")
}

// closingBrace is the index of the brace that closes the one at start, or -1.
func closingBrace(text string, start int) int {
	depth, inString, escaped := 0, false, false
	for index := start; index < len(text); index++ {
		char := text[index]
		switch {
		case inString && escaped:
			escaped = false
		case inString && char == '\\':
			escaped = true
		case inString && char == '"':
			inString = false
		case inString:
		case char == '"':
			inString = true
		case char == '{':
			depth++
		case char == '}':
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}
