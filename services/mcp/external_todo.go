package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	tododto "telebrain/application/todo/dto"
	"telebrain/domain/entityref"
	"telebrain/domain/mcpclient"
	"telebrain/domain/todo"
)

// externalAddArguments are the arguments of the mytodo_add of the external gateway; any other argument is dropped.
type externalAddArguments struct {
	Title          string  `json:"title"`
	Content        *string `json:"content"`
	DueAt          *string `json:"due_at"`
	IdempotencyKey string  `json:"idempotency_key"`
}

// addExternal adds the todo of an external client once per idempotency key and answers with its confirmation card.
func (tools *TodoTools) addExternal(ctx context.Context, clients mcpclient.Repository, clientID int64, arguments externalAddArguments) string {
	key := strings.TrimSpace(arguments.IdempotencyKey)
	if key == "" || utf8.RuneCountInString(key) > mcpclient.IdempotencyKeyMaxChars {
		return fmt.Sprintf("錯誤：idempotency_key 必填，最多 %d 字。", mcpclient.IdempotencyKeyMaxChars)
	}
	if strings.TrimSpace(arguments.Title) == "" {
		return blankTitleMessage
	}
	content := ""
	if arguments.Content != nil {
		content = *arguments.Content
	}
	input := tododto.CreateTodoInput{Title: arguments.Title, Content: content, DueAt: arguments.DueAt, Source: tododto.Source{ExternalClientID: &clientID}}
	id, _, err := tools.createTodo.HandleWith(ctx, input, func(ctx context.Context, draft todo.Draft) (int64, bool, error) {
		due := ""
		if draft.DueAt != nil {
			due = draft.DueAt.String()
		}
		return clients.CreateTodoOnce(ctx, clientID, key, mcpclient.RequestHash(draft.Title, draft.Content, due), draft)
	})
	switch {
	case errors.Is(err, mcpclient.ErrKeyReused):
		return "錯誤：idempotency_key 已用於不同內容。"
	case err != nil:
		return writeMessage(err, nil, 0)
	}
	return tools.card(ctx, actionAdd, id, fmt.Sprintf("已新增待辦 %s", entityref.Format(entityref.Todo, id)))
}
