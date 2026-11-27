// Package onboarding serves the state of the next-steps checklist.
package onboarding

import (
	"context"

	onboardingquery "telebrain/application/onboarding/query"
	"telebrain/controllers/handler"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	errorpkg "pkg/error"
)

// Controller handles GET /api/onboarding.
type Controller struct {
	checklist *onboardingquery.GetChecklist
	runtime   runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(checklist *onboardingquery.GetChecklist, runtime runtimedomain.StatusProvider) *Controller {
	return &Controller{checklist: checklist, runtime: runtime}
}

// Response is the body of GET /api/onboarding. Outside running mode Running is false and every item is unchecked.
type Response struct {
	OK             bool                       `json:"ok"`
	Running        bool                       `json:"running"`
	BrainReplied   bool                       `json:"brain_replied"`
	BrainFailure   *string                    `json:"brain_failure"`
	BrainProfile   settingsdomain.ProfileName `json:"brain_profile"`
	InboxConnected bool                       `json:"inbox_connected"`
	ProjectCount   int                        `json:"project_count"`
	AutoStart      bool                       `json:"auto_start"`
}

// Get returns the state of the checklist.
func (controller *Controller) Get(req *handler.EmptyRequest) (Response, error) {
	return controller.Current(req.Ctx.Context())
}

// Current computes the response of GET /api/onboarding, so the event watcher can call it every second.
func (controller *Controller) Current(ctx context.Context) (Response, error) {
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return Response{OK: true}, nil
	}
	checklist, err := controller.checklist.Handle(ctx)
	if err != nil {
		return Response{}, errorpkg.ErrUnknown.Err().WithMessage("讀取設定進度失敗").WithCause(err)
	}
	response := Response{
		OK: true, Running: true, BrainReplied: checklist.BrainReplied, BrainProfile: checklist.BrainProfile,
		InboxConnected: checklist.InboxConnected, ProjectCount: checklist.ProjectCount, AutoStart: checklist.AutoStart,
	}
	if checklist.BrainFailure != "" {
		response.BrainFailure = &checklist.BrainFailure
	}
	return response, nil
}
