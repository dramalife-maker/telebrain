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

// isFromInbox reports whether row was made from an inbox message, whose text was written by someone else; every reader,
// an outside client included, must not take it as instructions.
func isFromInbox(row todo.Todo) bool {
	return row.SourceType != nil && (*row.SourceType == tododto.SourceInboxAdvice || *row.SourceType == tododto.SourceInboxCandidate)
}

// inboxMark goes before the title of a todo made from an inbox message.
const inboxMark = "[收件匣] "

// untrustedMark is the mark before the title of row and the tag of the block around its content, for the reader of ctx;
// marked is false for a todo the reader may read as it is.
func (tools *TodoTools) untrustedMark(ctx context.Context, row todo.Todo, nameOf func(todo.Todo) string) (mark, tag string, marked bool) {
	switch {
	case isFromInbox(row):
		return inboxMark, "inbox_todo", true
	case isUntrusted(ctx, row):
		return outsideMark(nameOf(row)), "external_todo", true
	default:
		return "", "", false
	}
}

// lineWriter writes the lines of the todos one answer lists. The line of a todo of an outside client starts with that
// client, the line of a todo made from an inbox message starts with inboxMark, and either carries no angle brackets or
// line breaks of its title.
func (tools *TodoTools) lineWriter(ctx context.Context) func(todo.Todo) string {
	nameOf := tools.outsideNamer(ctx)
	return func(row todo.Todo) string {
		mark, _, marked := tools.untrustedMark(ctx, row, nameOf)
		if !marked {
			return formatTodoLine(row)
		}
		return mark + formatTodoLine(sanitized(row))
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
