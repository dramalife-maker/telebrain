package mcp

import (
	"context"
	"encoding/json"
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

// lineWriter writes the lines of the todos one answer lists. The line of a todo of an outside client starts with that
// client and carries no angle brackets or line breaks of its title.
func (tools *TodoTools) lineWriter(ctx context.Context) func(todo.Todo) string {
	var names map[int64]string
	return func(row todo.Todo) string {
		if !isUntrusted(ctx, row) {
			return formatTodoLine(row)
		}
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
		// the content stands in for a title that is empty once sanitized
		row.Title, row.Content = untrusted.Sanitize(row.Title), untrusted.Sanitize(row.Content)
		return "[外部:" + untrusted.Sanitize(name) + "] " + formatTodoLine(row)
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
