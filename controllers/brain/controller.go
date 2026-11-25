// Package brain serves the brain information API of the console.
package brain

import (
	"context"
	"log/slog"

	brainquery "telebrain/application/brain/query"
	"telebrain/controllers/handler"
	runtimedomain "telebrain/domain/runtime"
	"telebrain/entity"

	errorpkg "pkg/error"
)

// Controller handles GET /api/brain.
type Controller struct {
	info    *brainquery.GetBrainInfo
	runtime runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(info *brainquery.GetBrainInfo, runtime runtimedomain.StatusProvider) *Controller {
	return &Controller{info: info, runtime: runtime}
}

// Response is the body of GET /api/brain; the three fields are null while the brain is not running.
type Response struct {
	OK     bool    `json:"ok"`
	Agent  *string `json:"agent"`
	Model  *string `json:"model"`
	Source *string `json:"source"`
}

// Get returns the agent and model the brain of the home conversation runs with, and whether they come from its
// session or from the settings.
func (controller *Controller) Get(req *handler.EmptyRequest) (Response, error) {
	response, err := controller.Current(req.Ctx.Context())
	if err != nil {
		slog.Error("could not read the brain information", "error", err)
		return Response{}, errorpkg.ErrUnknown.Err().WithMessage("%s", err.Error()).WithCause(err)
	}
	return response, nil
}

// Current computes the response of GET /api/brain without logging, so the event watcher can call it every second.
func (controller *Controller) Current(ctx context.Context) (Response, error) {
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return Response{OK: true}, nil
	}
	info, err := controller.info.Handle(ctx)
	if err != nil {
		return Response{}, err
	}
	return Response{OK: true, Agent: &info.Agent, Model: info.Model, Source: &info.Source}, nil
}
