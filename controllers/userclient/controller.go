// Package userclient serves the user-account (MTProto) routes of the settings API: the login steps, the status and the
// recent dialogs.
package userclient

import (
	"errors"

	"telebrain/application/userclient/command"
	"telebrain/application/userclient/query"
	"telebrain/controllers/handler"
	"telebrain/domain/userclient"

	"github.com/gofiber/fiber/v3"
)

// timeLayout is RFC 3339 with a numeric offset, "+00:00" for UTC.
const timeLayout = "2006-01-02T15:04:05.999999999-07:00"

// pendingInProgress is the status value while a login waits for its next step.
const pendingInProgress = "in_progress"

// Controller handles /settings/api/user-client/*, GET /settings/api/inbox/recent-dialogs and
// GET /settings/api/inbox/search-dialogs.
type Controller struct {
	status   *query.GetStatus
	dialogs  *query.ListDialogs
	search   *query.SearchDialogs
	start    *command.StartLogin
	code     *command.SubmitCode
	password *command.SubmitPassword
}

// NewController creates the controller.
func NewController(status *query.GetStatus, dialogs *query.ListDialogs, search *query.SearchDialogs, start *command.StartLogin, code *command.SubmitCode, password *command.SubmitPassword) *Controller {
	return &Controller{status: status, dialogs: dialogs, search: search, start: start, code: code, password: password}
}

// StatusResponse is the body of GET /settings/api/user-client/status; it carries neither the session nor the api_hash.
type StatusResponse struct {
	OK                   bool    `json:"ok"`
	Connected            bool    `json:"connected"`
	UserClientConfigured bool    `json:"user_client_configured"`
	CredentialsStored    bool    `json:"credentials_stored"`
	Pending              *string `json:"pending"`
	ReceiveActive        bool    `json:"receive_active"`
	LastUpdateAt         *string `json:"last_update_at"`
	StallReconnectCount  int64   `json:"stall_reconnect_count"`
}

// StartRequest is the body of POST /settings/api/user-client/start.
type StartRequest struct {
	APIID   int32  `json:"api_id"`
	APIHash string `json:"api_hash"`
	Phone   string `json:"phone"`
}

// CodeRequest is the body of POST /settings/api/user-client/code.
type CodeRequest struct {
	Code string `json:"code"`
}

// PasswordRequest is the body of POST /settings/api/user-client/password.
type PasswordRequest struct {
	Password string `json:"password"`
}

// DialogResponse is one entry of the recent dialogs.
type DialogResponse struct {
	ChatID  int64   `json:"chat_id"`
	Title   *string `json:"title"`
	IsGroup bool    `json:"is_group"`
}

// DialogsResponse is the body of GET /settings/api/inbox/recent-dialogs.
type DialogsResponse struct {
	OK        bool             `json:"ok"`
	Connected bool             `json:"connected"`
	Dialogs   []DialogResponse `json:"dialogs"`
}

// Status reports whether the user client is connected and how its receive task is doing.
func (controller *Controller) Status(req *handler.EmptyRequest) (StatusResponse, error) {
	status := controller.status.Handle(req.Ctx.Context())
	response := StatusResponse{
		OK: true, Connected: status.Connected, UserClientConfigured: status.Configured, CredentialsStored: status.CredentialsStored, ReceiveActive: status.ReceiveActive,
		StallReconnectCount: status.StallReconnectCount,
	}
	if status.InProgress {
		pending := pendingInProgress
		response.Pending = &pending
	}
	if status.LastUpdateAt != nil {
		formatted := status.LastUpdateAt.UTC().Format(timeLayout)
		response.LastUpdateAt = &formatted
	}
	return response, nil
}

// SearchDialogs searches all the dialogs of the user account for the text of query q: HTTP 400 for an unusable text and
// 502 for a Telegram failure, both as {"ok": false, "error": ...}; not connected is an empty list.
func (controller *Controller) SearchDialogs(req *handler.EmptyRequest) error {
	result, err := controller.search.Handle(req.Ctx.Context(), req.Ctx.Query("q"))
	if err != nil {
		status := fiber.StatusBadGateway
		if _, invalid := errors.AsType[*query.InvalidSearchError](err); invalid {
			status = fiber.StatusBadRequest
		}
		return req.Ctx.Status(status).JSON(fiber.Map{"ok": false, "error": err.Error()})
	}
	return req.Ctx.JSON(dialogsResponse(result))
}

// Start asks Telegram for a login code.
func (controller *Controller) Start(req *handler.BodyRequest[StartRequest]) error {
	err := controller.start.Handle(req.Ctx.Context(), req.Body.APIID, req.Body.APIHash, req.Body.Phone)
	if err != nil {
		return refuse(req.Ctx, err)
	}
	return req.Ctx.JSON(fiber.Map{"ok": true, "step": command.StepNeedCode})
}

// Code submits the login code.
func (controller *Controller) Code(req *handler.BodyRequest[CodeRequest]) error {
	step, err := controller.code.Handle(req.Ctx.Context(), req.Body.Code)
	if err != nil {
		return refuse(req.Ctx, err)
	}
	return answer(req.Ctx, step)
}

// Password submits the 2FA password.
func (controller *Controller) Password(req *handler.BodyRequest[PasswordRequest]) error {
	if err := controller.password.Handle(req.Ctx.Context(), req.Body.Password); err != nil {
		return refuse(req.Ctx, err)
	}
	return answer(req.Ctx, command.StepAuthorized)
}

// RecentDialogs lists the recent dialogs of the user account; not connected is an empty list.
func (controller *Controller) RecentDialogs(req *handler.EmptyRequest) (DialogsResponse, error) {
	return dialogsResponse(controller.dialogs.Handle(req.Ctx.Context())), nil
}

func dialogsResponse(result query.Dialogs) DialogsResponse {
	response := DialogsResponse{OK: true, Connected: result.Connected, Dialogs: make([]DialogResponse, 0, len(result.Dialogs))}
	for _, dialog := range result.Dialogs {
		response.Dialogs = append(response.Dialogs, DialogResponse{ChatID: dialog.ChatID, Title: dialog.Title, IsGroup: dialog.IsGroup})
	}
	return response
}

func answer(ctx fiber.Ctx, step command.Step) error {
	if step == command.StepAuthorized {
		return ctx.JSON(fiber.Map{"ok": true, "step": step, "connected": true})
	}
	return ctx.JSON(fiber.Map{"ok": true, "step": step})
}

// refuse writes a failed step as {"ok": false, "error": ...}: HTTP 500 when the session could not be saved, 400 otherwise.
func refuse(ctx fiber.Ctx, err error) error {
	status := fiber.StatusBadRequest
	var unfinished *userclient.FinishError
	if errors.As(err, &unfinished) {
		status = fiber.StatusInternalServerError
	}
	return ctx.Status(status).JSON(fiber.Map{"ok": false, "error": err.Error()})
}
