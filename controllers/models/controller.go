// Package models serves the model catalog API of the console.
package models

import (
	"errors"
	"log/slog"

	"telebrain/application/modelcatalog"
	"telebrain/controllers/handler"
	domain "telebrain/domain/modelcatalog"

	errorpkg "pkg/error"
)

// Controller handles /api/models.
type Controller struct {
	list   *modelcatalog.ListModels
	toggle *modelcatalog.ToggleModel
}

// NewController creates the controller.
func NewController(list *modelcatalog.ListModels, toggle *modelcatalog.ToggleModel) *Controller {
	return &Controller{list: list, toggle: toggle}
}

// ListQuery is the query string of GET /api/models; Refresh is "1" to read the models from the CLI again.
type ListQuery struct {
	Profile string `query:"profile"`
	Refresh string `query:"refresh"`
}

// Model is a model as the console lists it.
type Model struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
}

// ListResponse is the body of GET /api/models.
type ListResponse struct {
	OK      bool    `json:"ok"`
	Profile string  `json:"profile"`
	Models  []Model `json:"models"`
	Notice  *string `json:"notice"`
}

// List returns the models of a profile.
func (controller *Controller) List(req *handler.QueryRequest[ListQuery]) (ListResponse, error) {
	listing, err := controller.list.Handle(req.Ctx.Context(), req.Query.Profile, req.Query.Refresh == "1")
	if err != nil {
		return ListResponse{}, failure(err, "讀取模型快取失敗")
	}
	models := make([]Model, 0, len(listing.Models))
	for _, model := range listing.Models {
		models = append(models, Model{ID: model.ID, Label: model.Label, Source: model.Source, Enabled: model.Enabled})
	}
	return ListResponse{OK: true, Profile: listing.Profile, Models: models, Notice: listing.Notice}, nil
}

// ToggleRequest is the body of PUT /api/models/toggle; every field is required.
type ToggleRequest struct {
	Profile *string `json:"profile"`
	ModelID *string `json:"model_id"`
	Enabled *bool   `json:"enabled"`
}

// OKResponse is the body of a successful change.
type OKResponse struct {
	OK bool `json:"ok"`
}

// Toggle switches a model on or off.
func (controller *Controller) Toggle(req *handler.BodyRequest[ToggleRequest]) error {
	body := req.Body
	if body.Profile == nil || body.ModelID == nil || body.Enabled == nil {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請求無法解析")
	}
	if err := controller.toggle.Handle(req.Ctx.Context(), *body.Profile, *body.ModelID, *body.Enabled); err != nil {
		return failure(err, "更新模型啟用狀態失敗")
	}
	return req.Ctx.JSON(OKResponse{OK: true})
}

// failure maps a catalog failure to the error the console shows: a refused request keeps its text, and anything
// unexpected answers failedMessage with the cause only in the log.
func failure(err error, failedMessage string) error {
	var rejection *domain.Rejection
	switch {
	case errors.As(err, &rejection) && rejection.NotFound:
		return errorpkg.ErrNotFound.Err().WithMessage("%s", rejection.Message)
	case errors.As(err, &rejection):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("%s", rejection.Message)
	default:
		slog.Error(failedMessage, "error", err)
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}
