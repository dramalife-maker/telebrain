// Package memory serves the memory API of the console.
package memory

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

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

// HabitChats names the inbox source chats of the habits; a chat without a title is absent.
type HabitChats interface {
	ChatTitles(ctx context.Context, ids []int64) (map[int64]string, error)
}

// Controller handles /api/memories, /api/memories/tags and /api/memories/{id}.
type Controller struct {
	listAll      *query.ListAllMemories
	labels       LabelProvider
	habitChats   HabitChats
	addMemory    *command.AddMemory
	updateMemory *command.UpdateMemory
	removeMemory *command.RemoveMemory
	listTags     *query.ListMemoryTags
	now          func() time.Time
}

// NewController creates the controller; now is time.Now in production.
func NewController(
	listAll *query.ListAllMemories,
	labels LabelProvider,
	habitChats HabitChats,
	addMemory *command.AddMemory,
	updateMemory *command.UpdateMemory,
	removeMemory *command.RemoveMemory,
	listTags *query.ListMemoryTags,
	now func() time.Time,
) *Controller {
	return &Controller{
		listAll: listAll, labels: labels, habitChats: habitChats, addMemory: addMemory, updateMemory: updateMemory, removeMemory: removeMemory,
		listTags: listTags, now: now,
	}
}

// Tags returns the tags in use.
func (controller *Controller) Tags(req *handler.EmptyRequest) (dto.TagsResponse, error) {
	tags, err := controller.listTags.Handle(req.Ctx.Context())
	if err != nil {
		return dto.TagsResponse{}, describe(err, "列出記憶標籤失敗")
	}
	return dto.TagsResponse{OK: true, Tags: tags}, nil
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
	var habitChatIDs []int64
	for _, stored := range memories {
		if stored.HabitChatID != nil {
			habitChatIDs = append(habitChatIDs, *stored.HabitChatID)
		}
	}
	habitChats, err := controller.habitChats.ChatTitles(req.Ctx.Context(), habitChatIDs)
	if err != nil {
		return dto.ListResponse{}, describe(err, "列出記憶失敗")
	}
	return dto.NewListResponse(memories, labels, habitChats, memory.Today(controller.now())), nil
}

// Create stores a memory; an empty chat id makes it global.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	stored, err := controller.addMemory.Handle(req.Ctx.Context(), command.AddInput{
		Content: req.Body.Content, Title: req.Body.Title, Tag: req.Body.Tag, ExpiresAt: req.Body.ExpiresAt,
		Scope: memory.Scope{ChatID: nonEmpty(req.Body.ChatID), ThreadID: nonEmpty(req.Body.MessageThreadID)},
	})
	if err != nil {
		return describe(err, "新增記憶失敗")
	}
	return req.Ctx.JSON(dto.CreateResponse{OK: true, ID: stored.ID})
}

// Update changes the given fields of the memory of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	_, err = controller.updateMemory.Handle(req.Ctx.Context(), command.UpdateInput{ID: id, Access: memory.AccessAny, Changes: memory.Changes{
		Content: req.Body.Content, Title: req.Body.Title, Tag: req.Body.Tag, ExpiresAt: req.Body.ExpiresAt, ClearHabitChat: req.Body.ClearHabitChat,
	}})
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
	case errors.Is(err, memory.ErrTitleTooLong):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("標題最多 %d 字", memory.MaxTitleChars)
	case errors.Is(err, memory.ErrTagTooLong):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("標籤最多 %d 字", memory.MaxTagChars)
	case errors.Is(err, memory.ErrExpiryFormat):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("有效期格式錯誤")
	case errors.Is(err, memory.ErrNoChanges):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("沒有要更新的欄位")
	case errors.Is(err, memory.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到該記憶")
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", strings.TrimSpace(failedMessage)).WithCause(err)
	}
}
