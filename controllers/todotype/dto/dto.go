// Package dto holds the JSON bodies of the todo type API.
package dto

import (
	"encoding/json"

	"telebrain/domain/todo"
)

// Type is a todo type with the number of todos that use it.
type Type struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	SortOrder     int64  `json:"sort_order"`
	TodoCount     int64  `json:"todo_count"`
	ConnectorID   *int64 `json:"connector_id"`
	AIInstruction string `json:"ai_instruction"`
}

// ListResponse is the body of GET /api/todo-types.
type ListResponse struct {
	OK    bool   `json:"ok"`
	Types []Type `json:"types"`
}

// NewListResponse converts the stored types.
func NewListResponse(types []todo.Type) ListResponse {
	result := make([]Type, 0, len(types))
	for _, stored := range types {
		result = append(result, Type{
			ID: stored.ID, Name: stored.Name, SortOrder: stored.SortOrder, TodoCount: stored.TodoCount,
			ConnectorID: stored.ConnectorID, AIInstruction: stored.AIInstruction,
		})
	}
	return ListResponse{OK: true, Types: result}
}

// CreateRequest is the body of POST /api/todo-types.
type CreateRequest struct {
	Name string `json:"name"`
}

// CreateResponse is the body of a created type.
type CreateResponse struct {
	OK bool  `json:"ok"`
	ID int64 `json:"id"`
}

// UpdateRequest is the body of PATCH /api/todo-types/{id}. A nil ConnectorID was omitted from the body;
// the JSON text "null" clears the connector.
type UpdateRequest struct {
	Name          *string         `json:"name"`
	SortOrder     *int64          `json:"sort_order"`
	ConnectorID   json.RawMessage `json:"connector_id"`
	AIInstruction *string         `json:"ai_instruction"`
}

// OKResponse is the body of a successful update.
type OKResponse struct {
	OK bool `json:"ok"`
}

// DeleteResponse is the body of a deleted type; Cleared is how many todos lost the type.
type DeleteResponse struct {
	OK      bool  `json:"ok"`
	Cleared int64 `json:"cleared"`
}
