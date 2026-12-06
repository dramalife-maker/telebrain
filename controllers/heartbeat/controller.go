// Package heartbeat serves the heartbeat section of the settings page: how many messages went out today and the
// custom checklist file.
package heartbeat

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"telebrain/controllers/handler"
	domain "telebrain/domain/heartbeat"

	errorpkg "pkg/error"
)

// ChecklistMaxBytes is the largest checklist the page may save.
const ChecklistMaxBytes = 64 * 1024

// Controller handles /api/heartbeat.
type Controller struct {
	notices   domain.NoticeStore
	checklist string
	now       func() time.Time
}

// NewController creates the controller; directory is the one that holds HEARTBEAT.md and now is time.Now in production.
func NewController(notices domain.NoticeStore, directory string, now func() time.Time) *Controller {
	return &Controller{notices: notices, checklist: filepath.Join(directory, domain.File), now: now}
}

// TodayResponse is the body of GET /api/heartbeat/today.
type TodayResponse struct {
	OK        bool `json:"ok"`
	Delivered int  `json:"delivered"`
	Cap       int  `json:"cap"`
}

// Today returns how many heartbeat messages were delivered on the Taiwan day of now.
func (controller *Controller) Today(req *handler.EmptyRequest) (TodayResponse, error) {
	delivered, err := controller.notices.CountDelivered(req.Ctx.Context(), controller.now())
	if err != nil {
		return TodayResponse{}, errorpkg.ErrUnknown.Err().WithMessage("讀取今天的心跳筆數失敗").WithCause(err)
	}
	return TodayResponse{OK: true, Delivered: delivered, Cap: domain.DailyCap}, nil
}

// ChecklistResponse is the body of GET /api/heartbeat/checklist.
type ChecklistResponse struct {
	OK      bool   `json:"ok"`
	Content string `json:"content"`
}

// GetChecklist returns the text of HEARTBEAT.md; a missing file reads as empty.
func (controller *Controller) GetChecklist(*handler.EmptyRequest) (ChecklistResponse, error) {
	content, err := os.ReadFile(controller.checklist)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ChecklistResponse{}, errorpkg.ErrUnknown.Err().WithMessage("讀取心跳清單失敗").WithCause(err)
	}
	return ChecklistResponse{OK: true, Content: string(content)}, nil
}

// ChecklistRequest is the body of PUT /api/heartbeat/checklist.
type ChecklistRequest struct {
	Content string `json:"content"`
}

// PutChecklist replaces HEARTBEAT.md through a temporary file of the same directory.
func (controller *Controller) PutChecklist(req *handler.BodyRequest[ChecklistRequest]) error {
	content := strings.ReplaceAll(req.Body.Content, "\r\n", "\n")
	if len(content) > ChecklistMaxBytes {
		return errorpkg.ErrInvalidParameter.Err().WithStatus(http.StatusBadRequest).WithMessage("心跳清單不可超過 %d KB", ChecklistMaxBytes/1024)
	}
	temporary := strings.TrimSuffix(controller.checklist, ".md") + ".md.tmp"
	if err := os.WriteFile(temporary, []byte(content), 0o644); err != nil {
		return errorpkg.ErrUnknown.Err().WithMessage("儲存心跳清單失敗").WithCause(err)
	}
	if err := os.Rename(temporary, controller.checklist); err != nil {
		return errorpkg.ErrUnknown.Err().WithMessage("儲存心跳清單失敗").WithCause(err)
	}
	return req.Ctx.JSON(fiberOK{OK: true})
}

type fiberOK struct {
	OK bool `json:"ok"`
}
