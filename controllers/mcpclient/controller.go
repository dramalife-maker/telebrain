// Package mcpclient serves the console APIs of the external AI connections.
package mcpclient

import (
	"errors"
	"strconv"

	"telebrain/application/mcpclient/command"
	"telebrain/application/mcpclient/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/mcpclient/dto"
	"telebrain/domain/mcpclient"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /settings/api/mcp-clients.
type Controller struct {
	list   *query.ListClients
	manage *command.ManageClients
	tags   *query.ListShareableTags
}

// NewController creates the controller.
func NewController(list *query.ListClients, manage *command.ManageClients, tags *query.ListShareableTags) *Controller {
	return &Controller{list: list, manage: manage, tags: tags}
}

// List returns the clients, and the tools and memory tags one may be given.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	clients, err := controller.list.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "讀取外部 AI 清單失敗")
	}
	tags, err := controller.tags.Handle(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "讀取記憶標籤失敗")
	}
	response := dto.ListResponse{OK: true, Clients: make([]dto.Client, 0, len(clients)), AvailableTools: controller.manage.AvailableTools(), AvailableTags: tags}
	for _, client := range clients {
		response.Clients = append(response.Clients, dto.Client{
			ID: client.ID, Name: client.Name, Enabled: client.Enabled,
			Tools: append([]string{}, client.Tools...), Tags: append([]string{}, client.Tags...),
			TokenHint: client.TokenHint, CreatedAt: client.CreatedAt, LastUsedAt: client.LastUsedAt, LockdownAt: client.LockdownAt,
		})
		if locked := client.LockdownAt; locked != nil && (response.LockdownAt == nil || locked.After(*response.LockdownAt)) {
			response.LockdownAt = locked
		}
	}
	return response, nil
}

// Create adds a client and answers with its token.
func (controller *Controller) Create(req *handler.BodyRequest[dto.CreateRequest]) error {
	id, token, err := controller.manage.Create(req.Ctx.Context(), req.Body.Name, req.Body.Tools, req.Body.Tags)
	if err != nil {
		return describe(err, "新增外部 AI 失敗")
	}
	return req.Ctx.JSON(dto.TokenResponse{OK: true, ID: id, Token: token})
}

// Update changes the client of the id path parameter.
func (controller *Controller) Update(req *handler.BodyRequest[dto.UpdateRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	if err := controller.manage.Update(req.Ctx.Context(), id, mcpclient.Change(req.Body)); err != nil {
		return describe(err, "修改外部 AI 失敗")
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Rotate gives the client a new token and answers with it.
func (controller *Controller) Rotate(req *handler.EmptyRequest) (dto.TokenResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.TokenResponse{}, err
	}
	token, err := controller.manage.Rotate(req.Ctx.Context(), id)
	if err != nil {
		return dto.TokenResponse{}, describe(err, "更換 token 失敗")
	}
	return dto.TokenResponse{OK: true, ID: id, Token: token}, nil
}

// Delete removes the client and its records.
func (controller *Controller) Delete(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	if err := controller.manage.Delete(req.Ctx.Context(), id); err != nil {
		return dto.OKResponse{}, describe(err, "刪除外部 AI 失敗")
	}
	return dto.OKResponse{OK: true}, nil
}

// RestoreLockdown enables the clients a lockdown paused.
func (controller *Controller) RestoreLockdown(req *handler.EmptyRequest) (dto.RestoreResponse, error) {
	restored, err := controller.manage.RestoreLockdown(req.Ctx.Context())
	if err != nil {
		return dto.RestoreResponse{}, describe(err, "恢復外部 AI 失敗")
	}
	return dto.RestoreResponse{OK: true, Restored: restored}, nil
}

// DismissLockdown clears the lockdown marks without enabling anyone.
func (controller *Controller) DismissLockdown(req *handler.EmptyRequest) (dto.OKResponse, error) {
	if err := controller.manage.DismissLockdown(req.Ctx.Context()); err != nil {
		return dto.OKResponse{}, describe(err, "清除緊急暫停標記失敗")
	}
	return dto.OKResponse{OK: true}, nil
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describe maps a failure to the error the console shows; unexpected failures answer failedMessage.
func describe(err error, failedMessage string) error {
	var invalid *mcpclient.InvalidError
	switch {
	case errors.As(err, &invalid):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", invalid.Message)
	case errors.Is(err, mcpclient.ErrNameTaken):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("已經有同名的 AI")
	case errors.Is(err, mcpclient.ErrNotFound):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這個 AI")
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}
