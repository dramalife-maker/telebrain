// Package selfupdate serves the update API of the settings page, /settings/api/update.
package selfupdate

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"telebrain/controllers/handler"
	"telebrain/services/desktop/selfupdate"

	errorpkg "pkg/error"
)

// Updates is the update of the running build.
type Updates interface {
	Status(ctx context.Context) selfupdate.Status
	Check(ctx context.Context) error
	Download() error
	Restart(ctx context.Context) error
	Skip(ctx context.Context, version string) error
	SetAutoCheck(ctx context.Context, isOn bool) error
}

// Controller handles the update routes; every action answers the status.
type Controller struct {
	updates Updates
}

// NewController creates the controller.
func NewController(updates Updates) *Controller { return &Controller{updates: updates} }

// Refusal is the body of a refused action.
type Refusal struct {
	OK   bool   `json:"ok"`
	Code string `json:"code"`
	// Detail names the running work of update_busy.
	Detail string `json:"detail,omitempty"`
	Error  string `json:"error"`
}

// Get returns the status.
func (controller *Controller) Get(req *handler.EmptyRequest) (selfupdate.Status, error) {
	return controller.updates.Status(req.Ctx.Context()), nil
}

// Check looks for a new version; a check that fails is told in the status.
func (controller *Controller) Check(req *handler.EmptyRequest) error {
	if err := controller.updates.Check(req.Ctx.Context()); errors.Is(err, selfupdate.ErrDisabled) {
		return refuse(req, err)
	}
	return req.Ctx.JSON(controller.updates.Status(req.Ctx.Context()))
}

// Download starts the download of the available version.
func (controller *Controller) Download(req *handler.EmptyRequest) error {
	if err := controller.updates.Download(); err != nil {
		return refuse(req, err)
	}
	return req.Ctx.JSON(controller.updates.Status(req.Ctx.Context()))
}

// Restart quits into the downloaded version.
func (controller *Controller) Restart(req *handler.EmptyRequest) error {
	if err := controller.updates.Restart(req.Ctx.Context()); err != nil {
		return refuse(req, err)
	}
	return req.Ctx.JSON(controller.updates.Status(req.Ctx.Context()))
}

// SkipRequest is the body of POST /settings/api/update/skip.
type SkipRequest struct {
	Version string `json:"version"`
}

// Skip stops telling about a version.
func (controller *Controller) Skip(req *handler.BodyRequest[SkipRequest]) error {
	version := strings.TrimSpace(req.Body.Version)
	if version == "" {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請提供 version")
	}
	if err := controller.updates.Skip(req.Ctx.Context(), version); err != nil {
		return refuse(&handler.EmptyRequest{Ctx: req.Ctx}, err)
	}
	return req.Ctx.JSON(controller.updates.Status(req.Ctx.Context()))
}

// AutoCheckRequest is the body of PUT /settings/api/update/auto-check.
type AutoCheckRequest struct {
	Enabled *bool `json:"enabled"`
}

// AutoCheck turns the scheduled checks on or off.
func (controller *Controller) AutoCheck(req *handler.BodyRequest[AutoCheckRequest]) error {
	if req.Body.Enabled == nil {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請提供 enabled")
	}
	if err := controller.updates.SetAutoCheck(req.Ctx.Context(), *req.Body.Enabled); err != nil {
		return err
	}
	return req.Ctx.JSON(controller.updates.Status(req.Ctx.Context()))
}

// refuse answers why an action was not done.
func refuse(req *handler.EmptyRequest, err error) error {
	status, refusal := http.StatusConflict, Refusal{}
	var busy *selfupdate.BusyError
	switch {
	case errors.As(err, &busy):
		refusal.Code, refusal.Detail, refusal.Error = "update_busy", busy.Work, "有"+busy.Work+"正在進行，完成後再重新啟動。"
	case errors.Is(err, selfupdate.ErrBackup):
		refusal.Code, refusal.Error = selfupdate.CodeBackupFailed, "無法備份目前的執行檔，沒有重新啟動。詳情請看日誌。"
	case errors.Is(err, selfupdate.ErrState):
		refusal.Code, refusal.Error = "update_state", "目前的更新狀態不能做這個動作。"
	case errors.Is(err, selfupdate.ErrDisabled):
		refusal.Code, refusal.Error = "update_disabled", "這個版本不支援自動更新。"
	default:
		status, refusal.Code, refusal.Error = http.StatusInternalServerError, selfupdate.CodeHelperFailed, "更新動作失敗，詳情請看日誌。"
	}
	return req.Ctx.Status(status).JSON(refusal)
}
