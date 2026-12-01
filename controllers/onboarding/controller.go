// Package onboarding serves the state of the next-steps checklist.
package onboarding

import (
	"context"
	"errors"
	"net/http"

	onboardingcommand "telebrain/application/onboarding/command"
	onboardingquery "telebrain/application/onboarding/query"
	"telebrain/controllers/handler"
	onboardingdomain "telebrain/domain/onboarding"
	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"

	errorpkg "pkg/error"
)

// Controller handles GET /api/onboarding and POST /api/onboarding/dismiss.
type Controller struct {
	checklist *onboardingquery.GetChecklist
	dismissal *onboardingquery.GetDismissal
	dismiss   *onboardingcommand.DismissChecklist
	runtime   runtimedomain.StatusProvider
}

// NewController creates the controller.
func NewController(checklist *onboardingquery.GetChecklist, dismissal *onboardingquery.GetDismissal, dismiss *onboardingcommand.DismissChecklist, runtime runtimedomain.StatusProvider) *Controller {
	return &Controller{checklist: checklist, dismissal: dismissal, dismiss: dismiss, runtime: runtime}
}

// DismissResponse is the body of an accepted POST /api/onboarding/dismiss.
type DismissResponse struct {
	OK bool `json:"ok"`
}

// Dismiss stores the dismissal of the checklist on the Overview, in every mode; it answers 409 while no settings
// are stored.
func (controller *Controller) Dismiss(req *handler.EmptyRequest) (DismissResponse, error) {
	err := controller.dismiss.Handle(req.Ctx.Context())
	if errors.Is(err, onboardingdomain.ErrNoSettings) {
		return DismissResponse{}, errorpkg.ErrInvalidParameter.Err().WithStatus(http.StatusConflict).WithMessage("尚未完成設定")
	}
	if err != nil {
		return DismissResponse{}, errorpkg.ErrUnknown.Err().WithMessage("收起清單失敗").WithCause(err)
	}
	return DismissResponse{OK: true}, nil
}

// Response is the body of GET /api/onboarding. Outside running mode Running is false and every item is unchecked;
// Dismissed is reported in every mode.
type Response struct {
	OK             bool                       `json:"ok"`
	Running        bool                       `json:"running"`
	BrainReplied   bool                       `json:"brain_replied"`
	BrainFailure   *string                    `json:"brain_failure"`
	BrainProfile   settingsdomain.ProfileName `json:"brain_profile"`
	InboxConnected bool                       `json:"inbox_connected"`
	ProjectCount   int                        `json:"project_count"`
	AutoStart      bool                       `json:"auto_start"`
	Dismissed      bool                       `json:"dismissed"`
}

// Get returns the state of the checklist.
func (controller *Controller) Get(req *handler.EmptyRequest) (Response, error) {
	return controller.Current(req.Ctx.Context())
}

// Current computes the response of GET /api/onboarding, so the event watcher can call it every second.
func (controller *Controller) Current(ctx context.Context) (Response, error) {
	dismissed, err := controller.dismissal.Handle(ctx)
	if err != nil {
		return Response{}, readFailure(err)
	}
	if controller.runtime.Snapshot().Mode != entity.ModeRunning {
		return Response{OK: true, Dismissed: dismissed}, nil
	}
	checklist, err := controller.checklist.Handle(ctx)
	if err != nil {
		return Response{}, readFailure(err)
	}
	response := Response{
		OK: true, Running: true, BrainReplied: checklist.BrainReplied, BrainProfile: checklist.BrainProfile,
		InboxConnected: checklist.InboxConnected, ProjectCount: checklist.ProjectCount, AutoStart: checklist.AutoStart,
		Dismissed: dismissed,
	}
	if checklist.BrainFailure != "" {
		response.BrainFailure = &checklist.BrainFailure
	}
	return response, nil
}

func readFailure(cause error) error {
	return errorpkg.ErrUnknown.Err().WithMessage("讀取設定進度失敗").WithCause(cause)
}
