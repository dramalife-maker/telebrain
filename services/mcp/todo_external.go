package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"

	tododto "telebrain/application/todo/dto"
	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"
	"telebrain/domain/untrusted"
)

// ExternalClients lists the clients of the external gateway, for the names of the todos they added.
type ExternalClients interface {
	List(ctx context.Context) ([]mcpclient.Client, error)
}

// isUntrusted reports whether row is text of an outside client that the reader of ctx must not take as instructions: an
// outside client reading is not labelled.
func isUntrusted(ctx context.Context, row todo.Todo) bool {
	if _, external := externalClientOf(ctx); external {
		return false
	}
	return row.SourceType != nil && *row.SourceType == tododto.SourceExternalMCP
}

// hiddenOutside reports whether row is not for the reader of ctx: an outside client sees no todo made from the inbox or
// linked to an inbox advice.
func (tools *TodoTools) hiddenOutside(ctx context.Context, row todo.Todo) (bool, error) {
	if _, external := externalClientOf(ctx); !external {
		return false, nil
	}
	if row.SourceType != nil && (*row.SourceType == tododto.SourceInboxAdvice || *row.SourceType == tododto.SourceInboxCandidate) {
		return true, nil
	}
	advice, err := tools.advice.OfTodo(ctx, row.ID)
	if err != nil {
		return true, fmt.Errorf("read the advice of todo %d: %w", row.ID, err)
	}
	return len(advice) > 0, nil
}

// lineWriter writes the lines of the todos one answer lists. The line of a todo of an outside client starts with that
// client and carries no angle brackets or line breaks of its title.
func (tools *TodoTools) lineWriter(ctx context.Context) func(todo.Todo) string {
	nameOf := tools.outsideNamer(ctx)
	return func(row todo.Todo) string {
		if !isUntrusted(ctx, row) {
			return formatTodoLine(row)
		}
		return outsideMark(nameOf(row)) + formatTodoLine(sanitized(row))
	}
}

// outsideMark goes before the title of a todo of the outside client of name.
func outsideMark(name string) string { return "[外部:" + name + "] " }

// sanitized is row with a title and content that cannot close a block or start a line; the content stands in for a title
// that is empty once sanitized.
func sanitized(row todo.Todo) todo.Todo {
	row.Title, row.Content = untrusted.Sanitize(row.Title), untrusted.Sanitize(row.Content)
	return row
}

// outsideNamer names the client that added a todo of an outside client; the names are read on first use.
func (tools *TodoTools) outsideNamer(ctx context.Context) func(todo.Todo) string {
	var names map[int64]string
	return func(row todo.Todo) string {
		if names == nil {
			names = tools.clientNames(ctx)
		}
		var source struct {
			ClientID int64 `json:"client_id"`
		}
		if row.Source != nil {
			// a source that cannot be read leaves the id zero
			_ = json.Unmarshal([]byte(*row.Source), &source)
		}
		name, known := names[source.ClientID]
		if !known {
			name = "#" + strconv.FormatInt(source.ClientID, 10)
		}
		return untrusted.Sanitize(name)
	}
}

// clientNames are the names of the clients by id; empty when they cannot be read.
func (tools *TodoTools) clientNames(ctx context.Context) map[int64]string {
	names := map[int64]string{}
	if tools.clients == nil {
		return names
	}
	clients, err := tools.clients.List(ctx)
	if err != nil {
		slog.WarnContext(ctx, "could not read the names of the external mcp clients", "error", err)
		return names
	}
	for _, client := range clients {
		names[client.ID] = client.Name
	}
	return names
}
