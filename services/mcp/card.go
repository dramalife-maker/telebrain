package mcp

import (
	"encoding/json"
	"fmt"
	"strings"

	"telebrain/domain/entityref"
	"telebrain/domain/todo"
)

// cardRelayInstruction ends every confirmation card.
const cardRelayInstruction = "【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。"

// cardAction is the kind of change a confirmation card reports.
type cardAction struct {
	icon  string
	label string
}

var (
	actionAdd      = cardAction{icon: "✅", label: "新增"}
	actionUpdate   = cardAction{icon: "✏️", label: "更新"}
	actionStart    = cardAction{icon: "▶️", label: "開始"}
	actionComplete = cardAction{icon: "✔️", label: "完成"}
	actionCancel   = cardAction{icon: "✖️", label: "取消"}
)

// richMarkdownControls are the characters escapeRichMarkdown prefixes with a backslash.
const richMarkdownControls = "\\*_~`|[]()<>#"

// escapeRichMarkdown escapes the Rich Markdown control characters of text.
func escapeRichMarkdown(text string) string {
	var builder strings.Builder
	builder.Grow(len(text) + 8)
	for _, character := range text {
		if strings.ContainsRune(richMarkdownControls, character) {
			builder.WriteByte('\\')
		}
		builder.WriteRune(character)
	}
	return builder.String()
}

// statusLabel is the display name of a todo status; an unknown status is shown as is.
func statusLabel(status string) string {
	switch status {
	case todo.StatusOpen:
		return "未開始"
	case todo.StatusDoing:
		return "進行中"
	case todo.StatusDone:
		return "已完成"
	case todo.StatusCancelled:
		return "已取消"
	default:
		return status
	}
}

// buildCard renders the confirmation card of a todo; mark goes before its title as it is, and connector is the connector
// its type routes to, or nil.
func buildCard(action cardAction, mark string, row todo.Todo, connector *todo.Connector) string {
	lines := []string{
		fmt.Sprintf("%s 已%s待辦 %s", action.icon, action.label, entityref.Format(entityref.Todo, row.ID)),
		mark + escapeRichMarkdown(row.DisplayTitle()),
	}
	segments := []string{"狀態：" + statusLabel(row.Status)}
	if name := trimmed(row.TypeName); name != "" {
		segments = append(segments, "類型："+name)
	}
	if row.StartAt != nil {
		segments = append(segments, "開始："+row.StartAt.String())
	}
	if row.DueAt != nil {
		segments = append(segments, "期限："+row.DueAt.String())
	}
	lines = append(lines, strings.Join(segments, "｜"))
	if connector != nil {
		lines = append(lines, connectorLines(row, *connector)...)
	}
	lines = append(lines, cardRelayInstruction)
	return strings.Join(lines, "\n")
}

// connectorLines returns the parameter line and the missing-parameter warning of a todo for its connector.
func connectorLines(row todo.Todo, connector todo.Connector) []string {
	stored := storedParams(row.Params)
	var pairs, missing []string
	for _, param := range connector.Params {
		value, hasValue := stored[param.Name]
		if shown := strings.TrimSpace(value); hasValue && shown != "" {
			pairs = append(pairs, param.Label+" "+escapeRichMarkdown(shown))
		}
		if param.Required {
			var storedValue *string
			if hasValue {
				storedValue = &value
			}
			if todo.ResolveParamValue(storedValue, param.Default) == "" {
				missing = append(missing, param.Label)
			}
		}
	}
	var lines []string
	if len(pairs) > 0 {
		lines = append(lines, "參數："+strings.Join(pairs, "、"))
	}
	if len(missing) > 0 {
		lines = append(lines, fmt.Sprintf("⚠️ 缺少參數：%s（補上後才會同步）", strings.Join(missing, "、")))
	}
	return lines
}

// storedParams returns the string values of the stored parameter object; anything else is ignored.
func storedParams(raw *string) map[string]string {
	result := map[string]string{}
	if raw == nil {
		return result
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(*raw), &object); err != nil {
		return result
	}
	for name, encoded := range object {
		var value string
		if err := json.Unmarshal(encoded, &value); err == nil {
			result[name] = value
		}
	}
	return result
}

func trimmed(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
