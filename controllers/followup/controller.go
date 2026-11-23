// Package followup serves the followup API of the console.
package followup

import (
	"errors"
	"log/slog"
	"time"

	followupquery "telebrain/application/followup/query"
	scheduling "telebrain/application/schedule"
	"telebrain/controllers/handler"
	"telebrain/domain/followup"

	errorpkg "pkg/error"
)

// timeLayout is a next run as the console shows it, in the scheduler timezone.
const timeLayout = "2006-01-02 15:04"

// Controller handles /api/followups.
type Controller struct {
	list     *followupquery.ListFollowups
	settings scheduling.SettingsSource
}

// NewController creates the controller.
func NewController(list *followupquery.ListFollowups, settings scheduling.SettingsSource) *Controller {
	return &Controller{list: list, settings: settings}
}

// Item is a followup in progress as the console lists it.
type Item struct {
	ID           int64  `json:"id"`
	Title        string `json:"title"`
	NextRun      string `json:"next_run"`
	AttemptCount int64  `json:"attempt_count"`
}

// ListResponse is the body of GET /api/followups.
type ListResponse struct {
	OK        bool   `json:"ok"`
	Followups []Item `json:"followups"`
}

// List returns the active followups with their next run in the scheduler timezone.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	settings, err := controller.settings.Handle(req.Ctx.Context())
	var invalid *scheduling.InvalidSettingsError
	if errors.As(err, &invalid) || errors.Is(err, scheduling.ErrSetupIncomplete) {
		return ListResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("%s", err.Error())
	}
	if err != nil {
		return ListResponse{}, listFailure(err)
	}
	zone, err := time.LoadLocation(settings.Timezone)
	if err != nil || settings.Timezone == "" {
		return ListResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("認不得的時區 %q", settings.Timezone)
	}
	rows, err := controller.list.Handle(req.Ctx.Context(), followup.ConsoleListLimit)
	if err != nil {
		return ListResponse{}, listFailure(err)
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		if row.Status == followup.StatusActive {
			items = append(items, Item{ID: row.ID, Title: row.Title, NextRun: row.NextRun.In(zone).Format(timeLayout), AttemptCount: row.AttemptCount})
		}
	}
	return ListResponse{OK: true, Followups: items}, nil
}

func listFailure(err error) error {
	slog.Error("could not list the followups", "error", err)
	return errorpkg.ErrUnknown.Err().WithMessage("列出進行中工作失敗").WithCause(err)
}
