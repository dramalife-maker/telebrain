// Package todo holds the todo model and its pure rules.
package todo

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits shared by every way of writing a todo.
const (
	TitleMaxChars      = 200
	ParamValueMaxChars = 500
	ParamMaxKeys       = 20
)

// Todo statuses.
const (
	StatusOpen      = "open"
	StatusDoing     = "doing"
	StatusDone      = "done"
	StatusCancelled = "cancelled"
)

// Errors a todo write can fail with; the adapters choose the text shown to the user.
var (
	ErrBlankTitle    = errors.New("blank title")
	ErrTitleTooLong  = errors.New("title too long")
	ErrBadDate       = errors.New("bad date")
	ErrStartAfterDue = errors.New("start after due")
	ErrUnknownType   = errors.New("unknown todo type")
	ErrInvalidStatus = errors.New("invalid status")
	ErrNotFound      = errors.New("todo not found")
	// ErrUnknownAdvice means the advice a todo should reference does not exist.
	ErrUnknownAdvice = errors.New("unknown advice")
)

// Parameter limit errors; their text is shown to the user as is.
var (
	ErrParamValueTooLong = fmt.Errorf("參數值不可超過 %d 字", ParamValueMaxChars)
	ErrTooManyParams     = fmt.Errorf("參數最多 %d 個", ParamMaxKeys)
)

// Todo is a stored todo with the name of its type.
type Todo struct {
	ID       int64
	Title    string
	Content  string
	Status   string
	DueAt    *When
	StartAt  *When
	TypeID   *int64
	TypeName *string
	// CompletedAt is the time the todo was completed.
	CompletedAt *time.Time
	SourceType  *string
	// Source is a JSON text identifying where the todo came from.
	Source *string
	// Params is a JSON object text of string values; nil when never written.
	Params *string
}

// DisplayTitle is the title, or the content when the title is empty.
func (todo Todo) DisplayTitle() string {
	if title := strings.TrimSpace(todo.Title); title != "" {
		return title
	}
	return todo.Content
}

// IsClosedStatus reports whether a todo with status needs nothing more: done or cancelled.
func IsClosedStatus(status string) bool { return status == StatusDone || status == StatusCancelled }

// IsValidStatus reports whether status is one of the four todo statuses.
func IsValidStatus(status string) bool {
	switch status {
	case StatusOpen, StatusDoing, StatusDone, StatusCancelled:
		return true
	}
	return false
}

// OptionalString distinguishes an omitted field (Set false) from null or empty (Set true, Value nil) and a text.
type OptionalString struct {
	Set   bool
	Value *string
}

// CleanTitle trims a title and checks it is present and at most TitleMaxChars characters.
func CleanTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "", ErrBlankTitle
	}
	if utf8.RuneCountInString(trimmed) > TitleMaxChars {
		return "", ErrTitleTooLong
	}
	return trimmed, nil
}

// MergeParams applies patch to the stored parameters JSON: an empty value removes the key.
// Stored text that is not a JSON object counts as empty.
func MergeParams(current *string, patch map[string]string) (map[string]string, error) {
	merged := map[string]string{}
	if current != nil {
		var stored map[string]json.RawMessage
		if json.Unmarshal([]byte(*current), &stored) == nil {
			for key, raw := range stored {
				var text string
				if json.Unmarshal(raw, &text) == nil {
					merged[key] = text
				}
			}
		}
	}
	for key, value := range patch {
		if value == "" {
			delete(merged, key)
			continue
		}
		if utf8.RuneCountInString(value) > ParamValueMaxChars {
			return nil, ErrParamValueTooLong
		}
		merged[key] = value
	}
	if len(merged) > ParamMaxKeys {
		return nil, ErrTooManyParams
	}
	return merged, nil
}

// EncodeParams is the JSON text stored for params; no parameters are stored as nil.
func EncodeParams(params map[string]string) (*string, error) {
	if len(params) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("encode params: %w", err)
	}
	text := string(encoded)
	return &text, nil
}
