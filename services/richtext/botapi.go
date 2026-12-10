package richtext

import (
	"encoding/json"
	"strings"
)

// botValue is a block, list item, table cell, caption or text of the Bot API JSON.
type botValue struct {
	Type            string          `json:"type"`
	Summary         json.RawMessage `json:"summary"`
	Text            json.RawMessage `json:"text"`
	Expression      string          `json:"expression"`
	AlternativeText string          `json:"alternative_text"`
	Username        string          `json:"username"`
	User            *struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	} `json:"user"`
	Items   []json.RawMessage   `json:"items"`
	Blocks  []json.RawMessage   `json:"blocks"`
	Cells   [][]json.RawMessage `json:"cells"`
	Caption json.RawMessage     `json:"caption"`
	Credit  json.RawMessage     `json:"credit"`
}

// FromBotAPI reads the rich_message of a Bot API message; what is not one reads as nothing.
func FromBotAPI(raw json.RawMessage) Content {
	built := &builder{}
	var message struct {
		Blocks []json.RawMessage `json:"blocks"`
	}
	if json.Unmarshal(raw, &message) == nil {
		for _, block := range message.Blocks {
			built.botBlock(block, 0)
		}
	}
	return built.content()
}

// botText is the words of a RichText: a string, an array of them or an object with a type.
func (built *builder) botText(raw json.RawMessage, depth int) string {
	if len(raw) == 0 || depth > maxDepth {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []json.RawMessage
	if json.Unmarshal(raw, &parts) == nil {
		var joined strings.Builder
		for _, part := range parts {
			joined.WriteString(built.botText(part, depth+1))
		}
		return joined.String()
	}
	var value botValue
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	switch value.Type {
	case "custom_emoji":
		return value.AlternativeText
	case "mathematical_expression":
		return value.Expression
	case "mention":
		if value.Username != "" {
			built.usernames = append(built.usernames, value.Username)
		}
	case "text_mention":
		if value.User != nil {
			built.ids = append(built.ids, value.User.ID)
			if value.User.Username != "" {
				built.usernames = append(built.usernames, value.User.Username)
			}
		}
	}
	return built.botText(value.Text, depth+1)
}

func (built *builder) botBlock(raw json.RawMessage, depth int) {
	if len(raw) == 0 || depth > maxDepth {
		return
	}
	var value botValue
	if json.Unmarshal(raw, &value) != nil {
		return
	}
	built.line(built.botText(value.Summary, 0))
	built.line(built.botText(value.Text, 0))
	built.line(value.Expression)
	for _, item := range value.Items {
		built.botBlock(item, depth+1)
	}
	for _, block := range value.Blocks {
		built.botBlock(block, depth+1)
	}
	// the caption of a table is its title and comes before the cells; elsewhere it comes after the content
	built.botCaption(value.Caption)
	for _, row := range value.Cells {
		cells := make([]string, 0, len(row))
		for _, cell := range row {
			var held botValue
			if json.Unmarshal(cell, &held) == nil {
				cells = append(cells, built.botText(held.Text, 0))
			}
		}
		built.line(strings.Join(cells, "\t"))
	}
	built.line(built.botText(value.Credit, 0))
}

// botCaption is a caption: either a text, or an object holding a text and a credit.
func (built *builder) botCaption(raw json.RawMessage) {
	if len(raw) == 0 {
		return
	}
	var value botValue
	if json.Unmarshal(raw, &value) == nil && value.Type == "" && (len(value.Text) > 0 || len(value.Credit) > 0) {
		built.line(built.botText(value.Text, 0))
		built.line(built.botText(value.Credit, 0))
		return
	}
	built.line(built.botText(raw, 0))
}
