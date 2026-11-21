// Package memory serves the memory API of the console.
package memory

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"telebrain/application/memory/command"
	"telebrain/application/memory/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/memory/dto"
	"telebrain/domain/memory"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// LabelProvider returns the chat labels by chat id.
type LabelProvider interface {
	Handle(ctx context.Context) (map[string]string, error)
}

// Controller handles /api/memories and /api/memories/{id}.
type Controller struct {
	listAll      *query.ListAllMemories
	labels       LabelProvider
	addMemory    *command.AddMemory
	updateMemory *command.UpdateMemory
	removeMemory *command.RemoveMemory
}

// NewController creates the controller.
func NewController(
	listAll *query.ListAllMemories,
	labels LabelProvider,
	addMemory *command.AddMemory,
	updateMemory *command.UpdateMemory,
	removeMemory *command.RemoveMemory,
) *Controller {
	return &Controller{listAll: listAll, labels: labels, addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory}
}

// List returns every memory with its chat label.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	memories, err := controller.listAll.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "列出記憶失敗")
	}
	labels, err := controller.labels.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "列出記憶失敗")
	}
	return dto.NewListResponse(memories, labels), nil
}

// Create stores a memory; an empty chat id makes it global.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	stored, err := controller.addMemory.Handle(req.Ctx.Context(), req.Body.Content, memory.Scope{
		ChatID: nonEmpty(req.Body.ChatID), ThreadID: nonEmpty(req.Body.MessageThreadID),
	})
	if err != nil {
		return describe(err, "新增記憶失敗")
	}
	return req.Ctx.JSON(dto.CreateResponse{OK: true, ID: stored.ID})
}

// Update replaces the content of the memory of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	_, err = controller.updateMemory.Handle(req.Ctx.Context(), command.UpdateInput{ID: id, Content: req.Body.Content, Access: memory.AccessAny})
	if err != nil {
		return describe(err, "更新記憶失敗")
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Delete removes the memory of the id path parameter.
func (controller *Controller) Delete(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	removed, err := controller.removeMemory.Handle(req.Ctx.Context(), id, memory.Scope{}, memory.AccessAny)
	if err != nil {
		return dto.OKResponse{}, describe(err, "刪除記憶失敗")
	}
	if !removed {
		return dto.OKResponse{}, describe(memory.ErrNotFound, "")
	}
	return dto.OKResponse{OK: true}, nil
}

func nonEmpty(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describe maps an application failure to the error the console shows; unexpected failures answer failedMessage.
func describe(err error, failedMessage string) error {
	switch {
	case errors.Is(err, memory.ErrEmpty):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("記憶內容不可為空")
	case errors.Is(err, memory.ErrTooLong):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("記憶內容超過字數上限")
	case errors.Is(err, memory.ErrAtLimit):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("此範圍記憶筆數已達上限")
	case errors.Is(err, memory.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到該記憶")
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", strings.TrimSpace(failedMessage)).WithCause(err)
	}
}
