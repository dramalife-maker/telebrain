// Package todotype serves the todo type API of the console.
package todotype

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	settingsquery "telebrain/application/settings/query"
	"telebrain/application/todotype/command"
	applicationdto "telebrain/application/todotype/dto"
	"telebrain/application/todotype/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/todotype/dto"
	"telebrain/domain/todo"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

const jsonNull = "null"

// Controller handles /api/todo-types and /api/todo-types/{id}.
type Controller struct {
	listTypes  *query.ListTodoTypes
	createType *command.CreateTodoType
	updateType *command.UpdateTodoType
	deleteType *command.DeleteTodoType
	names      *settingsquery.GetAssistantName
}

// NewController creates the controller.
func NewController(
	listTypes *query.ListTodoTypes,
	createType *command.CreateTodoType,
	updateType *command.UpdateTodoType,
	deleteType *command.DeleteTodoType,
	names *settingsquery.GetAssistantName,
) *Controller {
	return &Controller{listTypes: listTypes, createType: createType, updateType: updateType, deleteType: deleteType, names: names}
}

// List returns the types in display order.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	types, err := controller.listTypes.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "讀取")
	}
	return dto.NewListResponse(types), nil
}

// Create adds a type.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	id, err := controller.createType.Handle(req.Ctx.Context(), req.Body.Name)
	if err != nil {
		return describe(err, "新增")
	}
	return req.Ctx.Status(fiber.StatusCreated).JSON(dto.CreateResponse{OK: true, ID: id})
}

// Update applies the fields present in the body to the type of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	connectorID, err := optionalConnectorID(req.Body.ConnectorID)
	if err != nil {
		return err
	}
	err = controller.updateType.Handle(req.Ctx.Context(), applicationdto.UpdateTodoTypeInput{
		ID: id, Name: req.Body.Name, SortOrder: req.Body.SortOrder, ConnectorID: connectorID, Instruction: req.Body.AIInstruction,
	})
	if err != nil {
		return controller.describeUpdate(req.Ctx.Context(), err)
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Delete removes the type of the id path parameter and clears it from the todos that used it.
func (controller *Controller) Delete(req *handler.EmptyRequest) (dto.DeleteResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.DeleteResponse{}, err
	}
	cleared, err := controller.deleteType.Handle(req.Ctx.Context(), id)
	if err != nil {
		return dto.DeleteResponse{}, describe(err, "刪除")
	}
	return dto.DeleteResponse{OK: true, Cleared: cleared}, nil
}

func optionalConnectorID(raw json.RawMessage) (todo.OptionalInt64, error) {
	if len(raw) == 0 {
		return todo.OptionalInt64{}, nil
	}
	if string(raw) == jsonNull {
		return todo.OptionalInt64{Set: true}, nil
	}
	var number int64
	if err := json.Unmarshal(raw, &number); err != nil {
		return todo.OptionalInt64{}, errorpkg.ErrUnmarshalBody.Err().WithMessage("請求無法解析：connector_id 須為整數或 null")
	}
	return todo.OptionalInt64{Set: true, Value: &number}, nil
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describeUpdate is describe for an update, whose instruction error calls the assistant by its display name.
func (controller *Controller) describeUpdate(ctx context.Context, err error) error {
	if errors.Is(err, todo.ErrInstructionTooLong) {
		return invalid("給%s的說明不可超過 %d 字", controller.names.Handle(ctx), todo.TypeInstructionMaxChars)
	}
	return describe(err, "更新")
}

// describe maps an application failure to the error the console shows; action names the failed operation.
func describe(err error, action string) error {
	switch {
	case errors.Is(err, todo.ErrTypeEmpty):
		return invalid("類型名稱不可為空")
	case errors.Is(err, todo.ErrTypeTooLong):
		return invalid("類型名稱不可超過 %d 字", todo.TypeNameMaxChars)
	case errors.Is(err, todo.ErrTypeDuplicate):
		return invalid("已有同名的類型")
	case errors.Is(err, todo.ErrUnknownConnector):
		return invalid("找不到該連接器")
	case errors.Is(err, todo.ErrTypeNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到該類型")
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s待辦類型失敗", action).WithCause(err)
	}
}

func invalid(format string, arguments ...any) error {
	return errorpkg.ErrInvalidParameter.Err().WithMessage(format, arguments...)
}
