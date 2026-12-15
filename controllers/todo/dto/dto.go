// Package dto holds the request and response types of the todo API.
package dto

import (
	"encoding/json"
	"strings"
	"time"

	applicationdto "telebrain/application/todo/dto"
	"telebrain/domain/todo"

	"pkg/taipei"
)

// TypeRef is the todo type a todo belongs to.
type TypeRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Todo is a todo as the console shows it; the *_date and *_time fields split the matching *_at value.
type Todo struct {
	ID          int64           `json:"id"`
	Title       *string         `json:"title"`
	Content     string          `json:"content"`
	Status      string          `json:"status"`
	DueAt       *string         `json:"due_at"`
	DueDate     *string         `json:"due_date"`
	DueTime     *string         `json:"due_time"`
	StartAt     *string         `json:"start_at"`
	StartDate   *string         `json:"start_date"`
	StartTime   *string         `json:"start_time"`
	Type        *TypeRef        `json:"type"`
	CompletedAt *string         `json:"completed_at"`
	SourceType  *string         `json:"source_type"`
	Source      json.RawMessage `json:"source"`
	Params      json.RawMessage `json:"params"`
	// AdviceSync is none, syncing or stopped on the read of one todo that is linked to an advice; absent otherwise.
	AdviceSync string `json:"advice_sync,omitempty"`
}

// NewTodo converts a stored todo.
func NewTodo(row todo.Todo) Todo {
	dueAt, dueDate, dueTime := whenParts(row.DueAt)
	startAt, startDate, startTime := whenParts(row.StartAt)
	result := Todo{
		ID: row.ID, Content: row.Content, Status: row.Status,
		DueAt: dueAt, DueDate: dueDate, DueTime: dueTime,
		StartAt: startAt, StartDate: startDate, StartTime: startTime,
		CompletedAt: completedText(row.CompletedAt), SourceType: row.SourceType,
		Source: sourceValue(row.Source), Params: paramsValue(row.Params),
	}
	if title := strings.TrimSpace(row.Title); title != "" {
		result.Title = &title
	}
	if row.TypeID != nil && row.TypeName != nil {
		result.Type = &TypeRef{ID: *row.TypeID, Name: *row.TypeName}
	}
	return result
}

// offsetLayout is Taiwan time with its offset.
const offsetLayout = "2006-01-02 15:04:05-07:00"

// whenParts is the text, the date and the time of day of a start or due; all nil when unscheduled.
func whenParts(when *todo.When) (text, date, clock *string) {
	if when == nil {
		return nil, nil, nil
	}
	whenText, dateText := when.String(), when.Date()
	return &whenText, &dateText, when.Clock()
}

// completedText is the completion time as Taiwan time with its +08:00 offset.
func completedText(completedAt *time.Time) *string {
	if completedAt == nil {
		return nil
	}
	text := taipei.In(*completedAt).Format(offsetLayout)
	return &text
}

// sourceValue is the stored source JSON, the stored text as a JSON string when it is not JSON, or null.
func sourceValue(source *string) json.RawMessage {
	if source == nil || strings.TrimSpace(*source) == "" {
		return json.RawMessage("null")
	}
	text := strings.TrimSpace(*source)
	if json.Valid([]byte(text)) {
		return json.RawMessage(text)
	}
	quoted, _ := json.Marshal(text)
	return quoted
}

// paramsValue is the stored parameters when they are a JSON object, else null.
func paramsValue(params *string) json.RawMessage {
	if params == nil {
		return json.RawMessage("null")
	}
	var object struct{}
	if err := json.Unmarshal([]byte(*params), &object); err != nil {
		return json.RawMessage("null")
	}
	return json.RawMessage(*params)
}

// DetailResponse is the body of GET /api/todos/{id}.
type DetailResponse struct {
	OK   bool `json:"ok"`
	Todo Todo `json:"todo"`
}

// CompletedTodo is a done todo with its completion date and time in Taiwan time.
type CompletedTodo struct {
	Todo
	CompletedDate string `json:"completed_date"`
	CompletedTime string `json:"completed_time"`
}

// ListResponse is the body of GET /api/todos.
type ListResponse struct {
	OK        bool   `json:"ok"`
	Today     string `json:"today"`
	Timezone  string `json:"timezone"`
	Truncated bool   `json:"truncated"`
	Todos     []Todo `json:"todos"`
}

// NewListResponse converts the active list.
func NewListResponse(list applicationdto.ActiveTodos) ListResponse {
	todos := make([]Todo, 0, len(list.Todos))
	for _, row := range list.Todos {
		todos = append(todos, NewTodo(row))
	}
	return ListResponse{
		OK: true, Today: list.Today, Timezone: taipei.Name,
		Truncated: list.IsTruncated, Todos: todos,
	}
}

// CompletedRequest is the query of GET /api/todos/completed.
type CompletedRequest struct {
	From string `query:"from"`
	To   string `query:"to"`
}

// CompletedResponse is the body of GET /api/todos/completed.
type CompletedResponse struct {
	OK    bool            `json:"ok"`
	Todos []CompletedTodo `json:"todos"`
}

// NewCompletedResponse converts the completed list.
func NewCompletedResponse(rows []applicationdto.CompletedTodo) CompletedResponse {
	todos := make([]CompletedTodo, 0, len(rows))
	for _, row := range rows {
		todos = append(todos, CompletedTodo{Todo: NewTodo(row.Todo), CompletedDate: row.CompletedDate, CompletedTime: row.CompletedTime})
	}
	return CompletedResponse{OK: true, Todos: todos}
}

// CreateRequest is the body of POST /api/todos.
type CreateRequest struct {
	// Status is "open" or "doing"; omitted is open.
	Status  *string           `json:"status"`
	Title   string            `json:"title"`
	Content string            `json:"content"`
	TypeID  *int64            `json:"type_id"`
	StartAt *string           `json:"start_at"`
	DueAt   *string           `json:"due_at"`
	Params  map[string]string `json:"params"`
}

// CreateResponse is the body of a created todo or todo type.
type CreateResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

// OKResponse is the body of a successful update.
type OKResponse struct {
	OK bool `json:"ok"`
}

// UpdateRequest is the body of PATCH /api/todos/{id}. A field left nil was omitted from the body;
// the JSON text "null" is a field sent as null.
type UpdateRequest struct {
	Status  *string           `json:"status"`
	Title   json.RawMessage   `json:"title"`
	Content json.RawMessage   `json:"content"`
	TypeID  json.RawMessage   `json:"type_id"`
	StartAt json.RawMessage   `json:"start_at"`
	DueAt   json.RawMessage   `json:"due_at"`
	Params  map[string]string `json:"params"`
}
