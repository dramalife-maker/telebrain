package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// FlexibleID is an identifier a client may send as a string or as a number; null is the empty string.
type FlexibleID string

// UnmarshalJSON accepts a string, a number or null.
func (identifier *FlexibleID) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	switch {
	case bytes.Equal(trimmed, []byte("null")):
		*identifier = ""
	case len(trimmed) > 0 && trimmed[0] == '"':
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return fmt.Errorf("decode identifier: %w", err)
		}
		*identifier = FlexibleID(text)
	default:
		var number json.Number
		if err := json.Unmarshal(trimmed, &number); err != nil {
			return fmt.Errorf("identifier must be a string or a number: %w", err)
		}
		*identifier = FlexibleID(number.String())
	}
	return nil
}

// AddArguments are the arguments of mytodo_add.
type AddArguments struct {
	Title    string            `json:"title"`
	Content  *string           `json:"content"`
	Type     *string           `json:"type"`
	StartAt  *string           `json:"start_at"`
	DueAt    *string           `json:"due_at"`
	ChatID   FlexibleID        `json:"chat_id"`
	ThreadID FlexibleID        `json:"thread_id"`
	AdviceID *int64            `json:"advice_id"`
	Params   map[string]string `json:"params"`
}

// UpdateArguments are the arguments of mytodo_update; a nil field was omitted.
type UpdateArguments struct {
	TodoID  int64             `json:"todo_id"`
	Title   *string           `json:"title"`
	Content *string           `json:"content"`
	Type    *string           `json:"type"`
	StartAt *string           `json:"start_at"`
	DueAt   *string           `json:"due_at"`
	Params  map[string]string `json:"params"`
	// AdviceID is a number or a numeric string to link the todo to that advice, an empty string to unlink it; nil leaves it.
	AdviceID *FlexibleID `json:"advice_id"`
}

// ListArguments are the arguments of mytodo_list.
type ListArguments struct {
	Status *string `json:"status"`
}

// CompletedArguments are the arguments of mytodo_completed; To is the same day as From when empty.
type CompletedArguments struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// IDArguments are the arguments of mytodo_start, mytodo_complete and mytodo_cancel.
type IDArguments struct {
	TodoID int64 `json:"todo_id"`
}
