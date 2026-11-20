// Package todo serves the todo API of the console.
package todo

import (
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"telebrain/application/common/query"
	"telebrain/application/todo/command"
	applicationdto "telebrain/application/todo/dto"
	todoquery "telebrain/application/todo/query"
	"telebrain/controllers/todo/dto"
	"telebrain/domain/todo"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

const (
	fieldTypeMessage       = "欄位須為字串或 null"
	unknownTypeMessage     = "找不到這個類型"
	invalidStatusMessage   = "status 須為 open、doing、done 或 cancelled"
	invalidDateMessage     = "日期格式須為 YYYY-MM-DD 或 YYYY-MM-DD HH:MM"
	idParameterMessage     = "id 須為整數"
	jsonNull               = "null"
	writeFailedMessage     = "寫入待辦失敗"
	listFailedMessage      = "列出待辦失敗"
	completedFailedMessage = "列出已完成待辦失敗"
)

// Controller handles /api/todos, /api/todos/completed and /api/todos/{id}.
type Controller struct {
	createTodo    *command.CreateTodo
	updateTodo    *command.UpdateTodo
	listTodos     *todoquery.ListActiveTodos
	listCompleted *todoquery.ListCompletedTodos
}

// NewController creates the controller.
func NewController(
	createTodo *command.CreateTodo,
	updateTodo *command.UpdateTodo,
	listTodos *todoquery.ListActiveTodos,
	listCompleted *todoquery.ListCompletedTodos,
) *Controller {
	return &Controller{createTodo: createTodo, updateTodo: updateTodo, listTodos: listTodos, listCompleted: listCompleted}
}

// List returns the open and doing todos.
func (controller *Controller) List(ctx fiber.Ctx) (dto.ListResponse, error) {
	result, err := controller.listTodos.Handle(ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, listFailedMessage)
	}
	return dto.NewListResponse(result), nil
}

// ListCompleted returns the todos completed inside the local date range of the from and to query parameters.
func (controller *Controller) ListCompleted(ctx fiber.Ctx) (dto.CompletedResponse, error) {
	result, err := controller.listCompleted.Handle(ctx.Context(), applicationdto.ListCompletedInput{
		From: strings.TrimSpace(ctx.Query("from")), To: strings.TrimSpace(ctx.Query("to")),
	})
	if err != nil {
		return dto.CompletedResponse{}, describe(err, completedFailedMessage)
	}
	return dto.NewCompletedResponse(result), nil
}

// Create stores a new manual todo; a body without a title uses its content as the title.
func (controller *Controller) Create(ctx fiber.Ctx, request dto.CreateRequest) error {
	title, content := request.Title, request.Content
	if strings.TrimSpace(title) == "" {
		title, content = content, ""
	}
	id, err := controller.createTodo.Handle(ctx.Context(), applicationdto.CreateTodoInput{
		Title: title, Content: content, TypeID: request.TypeID, StartAt: request.StartAt, DueAt: request.DueAt,
		Params: request.Params, Source: applicationdto.Source{Manual: true},
	})
	if err != nil {
		return describe(err, writeFailedMessage)
	}
	return ctx.Status(fiber.StatusCreated).JSON(dto.CreateResponse{OK: true, ID: id})
}

// Update applies the fields present in the body to the todo of the id path parameter.
func (controller *Controller) Update(ctx fiber.Ctx, request dto.UpdateRequest) error {
	input, err := updateInput(request)
	if err != nil {
		return err
	}
	if input.ID, err = idParameter(ctx); err != nil {
		return err
	}
	if err := controller.updateTodo.Handle(ctx.Context(), input); err != nil {
		return describe(err, writeFailedMessage)
	}
	return ctx.JSON(dto.OKResponse{OK: true})
}

func updateInput(request dto.UpdateRequest) (applicationdto.UpdateTodoInput, error) {
	input := applicationdto.UpdateTodoInput{Params: request.Params}
	if request.Status != nil {
		status := strings.TrimSpace(*request.Status)
		input.Status = &status
	}
	if len(request.Title) > 0 {
		title, err := clearableText(request.Title)
		if err != nil {
			return input, err
		}
		if title.Value == nil {
			return input, describe(todo.ErrBlankTitle, writeFailedMessage)
		}
		input.Title = title.Value
	}
	var err error
	if input.Content, err = clearableText(request.Content); err != nil {
		return input, err
	}
	if input.TypeID, err = clearableTypeID(request.TypeID); err != nil {
		return input, err
	}
	if input.StartAt, err = clearableText(request.StartAt); err != nil {
		return input, err
	}
	if input.DueAt, err = clearableText(request.DueAt); err != nil {
		return input, err
	}
	return input, nil
}

// clearableText reads an omitted field as unset, null as a clear and a string as a value.
func clearableText(raw json.RawMessage) (todo.OptionalString, error) {
	if len(raw) == 0 {
		return todo.OptionalString{}, nil
	}
	if string(raw) == jsonNull {
		return todo.OptionalString{Set: true}, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return todo.OptionalString{}, errorpkg.ErrInvalidParameter.Err().WithMessage(fieldTypeMessage)
	}
	return todo.OptionalString{Set: true, Value: &text}, nil
}

// clearableTypeID reads an omitted field as unset; null and a blank string clear the type; a number or numeric string sets it.
func clearableTypeID(raw json.RawMessage) (todo.OptionalInt64, error) {
	if len(raw) == 0 {
		return todo.OptionalInt64{}, nil
	}
	if string(raw) == jsonNull {
		return todo.OptionalInt64{Set: true}, nil
	}
	var number int64
	if err := json.Unmarshal(raw, &number); err == nil {
		return todo.OptionalInt64{Set: true, Value: &number}, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		text = strings.TrimSpace(text)
		if text == "" {
			return todo.OptionalInt64{Set: true}, nil
		}
		if parsed, err := strconv.ParseInt(text, 10, 64); err == nil {
			return todo.OptionalInt64{Set: true, Value: &parsed}, nil
		}
	}
	return todo.OptionalInt64{}, errorpkg.ErrInvalidParameter.Err().WithMessage(unknownTypeMessage)
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage(idParameterMessage)
	}
	return id, nil
}

// describe maps an application failure to the error the console shows; unexpected failures answer failedMessage.
func describe(err error, failedMessage string) error {
	var rangeError *applicationdto.InvalidRangeError
	switch {
	case errors.Is(err, todo.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到待辦")
	case errors.Is(err, todo.ErrBlankTitle):
		return invalid("標題不能空白")
	case errors.Is(err, todo.ErrTitleTooLong):
		return invalid("標題不可超過 200 字")
	case errors.Is(err, todo.ErrBadDate):
		return invalid(invalidDateMessage)
	case errors.Is(err, todo.ErrStartAfterDue):
		return invalid("開始時間不可晚於期限")
	case errors.Is(err, todo.ErrBadTimezone):
		return invalid("認不得的時區")
	case errors.Is(err, todo.ErrUnknownType):
		return invalid(unknownTypeMessage)
	case errors.Is(err, todo.ErrInvalidStatus):
		return invalid(invalidStatusMessage)
	case errors.Is(err, todo.ErrParamValueTooLong), errors.Is(err, todo.ErrTooManyParams), query.IsInvalidSettings(err):
		return invalid(err.Error())
	case errors.As(err, &rangeError):
		return invalid(rangeError.Message)
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithError(err)
	}
}

func invalid(message string) error {
	return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", message)
}
