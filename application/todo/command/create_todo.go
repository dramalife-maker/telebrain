// Package command holds the todo write use cases; each publishes the todos topic after its write succeeds.
package command

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"telebrain/application/todo/dto"
	"telebrain/domain/event"
	"telebrain/domain/todo"
)

// CreateTodo validates and stores a new todo.
type CreateTodo struct {
	repository todo.Repository
	publisher  event.Publisher
	now        func() time.Time
}

// NewCreateTodo creates the command; now is time.Now in production.
func NewCreateTodo(repository todo.Repository, publisher event.Publisher, now func() time.Time) *CreateTodo {
	return &CreateTodo{repository: repository, publisher: publisher, now: now}
}

// Handle returns the id of the new todo. Validation failures are the errors of package todo.
func (command *CreateTodo) Handle(ctx context.Context, input dto.CreateTodoInput) (int64, error) {
	id, _, err := command.HandleWith(ctx, input, func(ctx context.Context, draft todo.Draft) (int64, bool, error) {
		id, err := command.repository.Create(ctx, draft)
		return id, true, err
	})
	return id, err
}

// HandleWith validates input like Handle and stores the todo with insert, which reports whether it stored a new one;
// only then is the write published.
func (command *CreateTodo) HandleWith(ctx context.Context, input dto.CreateTodoInput, insert func(context.Context, todo.Draft) (int64, bool, error)) (int64, bool, error) {
	// 1. 驗證標題與參數
	title, err := todo.CleanTitle(input.Title)
	if err != nil {
		return 0, false, err
	}
	params, err := todo.MergeParams(nil, input.Params)
	if err != nil {
		return 0, false, err
	}
	encodedParams, err := todo.EncodeParams(params)
	if err != nil {
		return 0, false, err
	}

	status := todo.StatusOpen
	if input.Status != nil {
		status = *input.Status
	}
	if status != todo.StatusOpen && status != todo.StatusDoing {
		return 0, false, todo.ErrInvalidStatus
	}

	// 2. 驗證時間與類型
	startAt, err := todo.NormalizeWhen(input.StartAt)
	if err != nil {
		return 0, false, err
	}
	dueAt, err := todo.NormalizeWhen(input.DueAt)
	if err != nil {
		return 0, false, err
	}
	if startAt != nil && dueAt != nil && startAt.After(*dueAt) {
		return 0, false, todo.ErrStartAfterDue
	}
	if input.TypeID != nil {
		if err := requireType(ctx, command.repository, *input.TypeID); err != nil {
			return 0, false, err
		}
	}

	// 3. 決定來源
	sourceType, source, err := resolveSource(ctx, command.repository, input.Source)
	if err != nil {
		return 0, false, err
	}

	// 4. 寫入並發布
	now := command.now()
	draft := todo.Draft{
		Status: status,
		Title:  title, Content: strings.TrimSpace(input.Content), TypeID: input.TypeID,
		StartAt: todo.StartWhenBecomingDoing(todo.StatusOpen, status, startAt, now), DueAt: dueAt, SourceType: sourceType, Source: source, Params: encodedParams, At: now,
	}
	if sourceType != nil && *sourceType == dto.SourceInboxAdvice {
		draft.AdviceID = input.Source.AdviceID
		draft.RecordAdviceContent = input.Source.AdviceOrigin != nil
	}
	id, created, err := insert(ctx, draft)
	if err != nil {
		return 0, false, fmt.Errorf("create todo: %w", err)
	}
	if created {
		command.publisher.Publish(event.TopicTodos)
	}
	return id, created, nil
}

func requireType(ctx context.Context, repository todo.Repository, typeID int64) error {
	exists, err := repository.TypeExists(ctx, typeID)
	if err != nil {
		return fmt.Errorf("check todo type: %w", err)
	}
	if !exists {
		return todo.ErrUnknownType
	}
	return nil
}

// resolveSource returns the source_type and source texts of a todo; a manual source wins over an
// advice, which wins over an inbox candidate, which wins over a chat.
func resolveSource(ctx context.Context, repository todo.Repository, source dto.Source) (*string, *string, error) {
	switch {
	case source.Manual:
		return textPointer(dto.SourceManual), textPointer(dto.ManualSourceDetail), nil
	case source.AdviceID != nil:
		exists, err := repository.AdviceExists(ctx, *source.AdviceID)
		if err != nil {
			return nil, nil, fmt.Errorf("check advice: %w", err)
		}
		if !exists {
			return nil, nil, todo.ErrUnknownAdvice
		}
		origin := ""
		if source.AdviceOrigin != nil {
			origin = *source.AdviceOrigin
		}
		detail, err := json.Marshal(struct {
			AdviceID int64  `json:"advice_id"`
			Origin   string `json:"origin,omitempty"`
		}{*source.AdviceID, origin})
		if err != nil {
			return nil, nil, fmt.Errorf("encode advice source: %w", err)
		}
		return textPointer(dto.SourceInboxAdvice), textPointer(string(detail)), nil
	}
	if source.ExternalClientID != nil {
		detail, err := json.Marshal(struct {
			ClientID int64 `json:"client_id"`
		}{*source.ExternalClientID})
		if err != nil {
			return nil, nil, fmt.Errorf("encode external client source: %w", err)
		}
		return textPointer(dto.SourceExternalMCP), textPointer(string(detail)), nil
	}
	if source.InboxCandidate != nil {
		detail, err := json.Marshal(struct {
			ChatID    int64   `json:"chat_id"`
			ThreadID  *string `json:"thread_id"`
			MessageID int64   `json:"message_id"`
			Origin    string  `json:"origin,omitempty"`
		}{source.InboxCandidate.ChatID, source.InboxCandidate.ThreadID, source.InboxCandidate.MessageID, source.InboxCandidate.Origin})
		if err != nil {
			return nil, nil, fmt.Errorf("encode inbox candidate source: %w", err)
		}
		return textPointer(dto.SourceInboxCandidate), textPointer(string(detail)), nil
	}
	chatID := strings.TrimSpace(source.ChatID)
	if chatID == "" {
		return nil, nil, nil
	}
	var chatValue json.RawMessage
	if number, err := strconv.ParseInt(chatID, 10, 64); err == nil {
		chatValue = json.RawMessage(strconv.FormatInt(number, 10))
	} else {
		quoted, marshalErr := json.Marshal(chatID)
		if marshalErr != nil {
			return nil, nil, fmt.Errorf("encode chat id: %w", marshalErr)
		}
		chatValue = quoted
	}
	var threadID *string
	if trimmed := strings.TrimSpace(source.ThreadID); trimmed != "" {
		threadID = &trimmed
	}
	detail, err := json.Marshal(struct {
		ChatID   json.RawMessage `json:"chat_id"`
		ThreadID *string         `json:"thread_id"`
	}{chatValue, threadID})
	if err != nil {
		return nil, nil, fmt.Errorf("encode chat source: %w", err)
	}
	return textPointer(dto.SourceChat), textPointer(string(detail)), nil
}

func textPointer(text string) *string { return &text }
