// Package followup serves the followup API of the console.
package followup

import (
	"log/slog"

	followupquery "telebrain/application/followup/query"
	"telebrain/controllers/handler"
	"telebrain/domain/followup"

	errorpkg "pkg/error"
	"pkg/taipei"
)

// timeLayout is a next run as the console shows it, in Taiwan time.
const timeLayout = "2006-01-02 15:04"

// Controller handles /api/followups.
type Controller struct {
	list *followupquery.ListFollowups
}

// NewController creates the controller.
func NewController(list *followupquery.ListFollowups) *Controller {
	return &Controller{list: list}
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

// List returns the active followups with their next run in Taiwan time.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	rows, err := controller.list.Handle(req.Ctx.Context(), followup.ConsoleListLimit)
	if err != nil {
		return ListResponse{}, listFailure(err)
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		if row.Status == followup.StatusActive {
			items = append(items, Item{ID: row.ID, Title: row.Title, NextRun: taipei.In(row.NextRun).Format(timeLayout), AttemptCount: row.AttemptCount})
		}
	}
	return ListResponse{OK: true, Followups: items}, nil
}

func listFailure(err error) error {
	slog.Error("could not list the followups", "error", err)
	return errorpkg.ErrUnknown.Err().WithMessage("列出進行中工作失敗").WithCause(err)
}
