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

// Item is a followup as the console lists it; Project is null without a project and ResultSummary until a result exists.
type Item struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Status        string  `json:"status"`
	AgentType     string  `json:"agent_type"`
	Project       *string `json:"project"`
	NextRun       string  `json:"next_run"`
	AttemptCount  int64   `json:"attempt_count"`
	ResultSummary *string `json:"result_summary"`
}

// ListQuery is the query string of GET /api/followups; an empty Status means active.
type ListQuery struct {
	Status string `query:"status"`
}

// ListResponse is the body of GET /api/followups.
type ListResponse struct {
	OK        bool   `json:"ok"`
	Followups []Item `json:"followups"`
}

// List returns the followups of one status with their next run in Taiwan time.
func (controller *Controller) List(req *handler.QueryRequest[ListQuery]) (ListResponse, error) {
	status := req.Query.Status
	if status == "" {
		status = followup.StatusActive
	}
	if !followup.ValidStatus(status) {
		return ListResponse{}, errorpkg.ErrInvalidParameter.Err().WithMessage("status 只接受 active、done、abandoned")
	}
	rows, err := controller.list.ByStatus(req.Ctx.Context(), status, followup.ConsoleListLimit)
	if err != nil {
		return ListResponse{}, listFailure(err)
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, Item{
			ID: row.ID, Title: row.Title, Status: row.Status, AgentType: row.AgentType, Project: row.ProjectName,
			NextRun: taipei.In(row.NextRun).Format(timeLayout), AttemptCount: row.AttemptCount, ResultSummary: row.ResultSummary,
		})
	}
	return ListResponse{OK: true, Followups: items}, nil
}

func listFailure(err error) error {
	slog.Error("could not list the followups", "error", err)
	return errorpkg.ErrUnknown.Err().WithMessage("列出進行中工作失敗").WithCause(err)
}
