// Package todo serves the todo API of the console.
package todo

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	inboxcommand "telebrain/application/inbox/command"
	inboxquery "telebrain/application/inbox/query"
	"telebrain/application/todo/command"
	applicationdto "telebrain/application/todo/dto"
	todoquery "telebrain/application/todo/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/todo/dto"
	"telebrain/domain/inbox"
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
	readFailedMessage      = "讀取待辦失敗"
)

// Controller handles /api/todos, /api/todos/completed and /api/todos/{id}.
type Controller struct {
	createTodo    *command.CreateTodo
	updateTodo    *command.UpdateTodo
	listTodos     *todoquery.ListActiveTodos
	listCompleted *todoquery.ListCompletedTodos
	getTodo       *todoquery.GetTodo
	adviceSync    *inboxquery.TodoAdviceSync
	resumeSync    *inboxcommand.ResumeAdviceSync
}

// NewController creates the controller.
func NewController(
	createTodo *command.CreateTodo,
	updateTodo *command.UpdateTodo,
	listTodos *todoquery.ListActiveTodos,
	listCompleted *todoquery.ListCompletedTodos,
	getTodo *todoquery.GetTodo,
	adviceSync *inboxquery.TodoAdviceSync,
	resumeSync *inboxcommand.ResumeAdviceSync,
) *Controller {
	return &Controller{createTodo: createTodo, updateTodo: updateTodo, listTodos: listTodos, listCompleted: listCompleted, getTodo: getTodo,
		adviceSync: adviceSync, resumeSync: resumeSync}
}

// ResumeAdviceSync has the todo of the id path parameter follow its advice again, overwriting its content.
func (controller *Controller) ResumeAdviceSync(req *handler.EmptyRequest) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	if _, err := controller.getTodo.Handle(req.Ctx.Context(), id); err != nil {
		return describe(err, readFailedMessage)
	}
	if err := controller.resumeSync.Handle(req.Ctx.Context(), id); err != nil {
		return describe(err, writeFailedMessage)
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Get returns the todo of the id path parameter, whatever its status.
func (controller *Controller) Get(req *handler.EmptyRequest) (dto.DetailResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.DetailResponse{}, err
	}
	row, err := controller.getTodo.Handle(req.Ctx.Context(), id)
	if err != nil {
		return dto.DetailResponse{}, describe(err, readFailedMessage)
	}
	detail := dto.NewTodo(row)
	state, err := controller.adviceSync.State(req.Ctx.Context(), id)
	if err != nil {
		return dto.DetailResponse{}, describe(err, readFailedMessage)
	}
	detail.AdviceSync = string(state)
	return dto.DetailResponse{OK: true, Todo: detail}, nil
}

// List returns the open and doing todos.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	result, err := controller.listTodos.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, listFailedMessage)
	}
	return dto.NewListResponse(result), nil
}

// ListCompleted returns the todos completed inside the local date range of the from and to query parameters.
func (controller *Controller) ListCompleted(req *handler.QueryRequest[dto.CompletedRequest]) (dto.CompletedResponse, error) {
	result, err := controller.listCompleted.Handle(req.Ctx.Context(), applicationdto.ListCompletedInput{
		From: strings.TrimSpace(req.Query.From), To: strings.TrimSpace(req.Query.To),
	})
	if err != nil {
		return dto.CompletedResponse{}, describe(err, completedFailedMessage)
	}
	return dto.NewCompletedResponse(result), nil
}

// Create stores a new manual todo; a body without a title uses its content as the title.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	title, content := req.Body.Title, req.Body.Content
	if strings.TrimSpace(title) == "" {
		title, content = content, ""
	}
	id, err := controller.createTodo.Handle(req.Ctx.Context(), applicationdto.CreateTodoInput{
		Status: req.Body.Status, Title: title, Content: content, TypeID: req.Body.TypeID, StartAt: req.Body.StartAt, DueAt: req.Body.DueAt,
		Params: req.Body.Params, Source: applicationdto.Source{Manual: true},
	})
	if err != nil {
		return describe(err, writeFailedMessage)
	}
	return req.Ctx.Status(fiber.StatusCreated).JSON(dto.CreateResponse{OK: true, ID: id})
}

// Update applies the fields present in the body to the todo of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	input, err := updateInput(req.Body)
	if err != nil {
		return err
	}
	if input.ID, err = idParameter(req.Ctx); err != nil {
		return err
	}
	if err := controller.updateTodo.Handle(req.Ctx.Context(), input); err != nil {
		return describe(err, writeFailedMessage)
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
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
	case errors.Is(err, inbox.ErrTodoClosed):
		return conflict("已完成或已取消的待辦不能恢復自動更新")
	case errors.Is(err, inbox.ErrTodoWithoutAdvice):
		return conflict("這張待辦沒有連到建議")
	case errors.Is(err, inbox.ErrOriginMissing):
		return conflict("找不到原始訊息紀錄，無法恢復自動更新")
	case errors.Is(err, inbox.ErrAdviceUnreadable):
		return conflict("這張建議沒有可用的內容，無法恢復自動更新")
	case errors.Is(err, todo.ErrBlankTitle):
		return invalid("標題不能空白")
	case errors.Is(err, todo.ErrTitleTooLong):
		return invalid(fmt.Sprintf("標題不可超過 %d 字", todo.TitleMaxChars))
	case errors.Is(err, todo.ErrBadDate):
		return invalid(invalidDateMessage)
	case errors.Is(err, todo.ErrStartAfterDue):
		return invalid("開始時間不可晚於期限")
	case errors.Is(err, todo.ErrUnknownType):
		return invalid(unknownTypeMessage)
	case errors.Is(err, todo.ErrInvalidStatus):
		return invalid(invalidStatusMessage)
	case errors.Is(err, todo.ErrParamValueTooLong), errors.Is(err, todo.ErrTooManyParams):
		return invalid(err.Error())
	case errors.As(err, &rangeError):
		return invalid(rangeError.Message)
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}

func invalid(message string) error {
	return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", message)
}

// conflict is a request the state of the todo refuses.
func conflict(message string) error {
	refused := errorpkg.ErrInvalidParameter.Err().WithMessage("%s", message)
	refused.StatusCode = http.StatusConflict
	return refused
}
