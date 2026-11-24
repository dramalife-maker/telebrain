// Package settings serves the settings API.
package settings

import (
	"errors"

	"telebrain/application/settings/command"
	applicationdto "telebrain/application/settings/dto"
	"telebrain/application/settings/query"
	"telebrain/controllers/handler"
	"telebrain/controllers/settings/dto"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Controller handles GET/PUT /settings/api/config and POST /settings/api/apply.
type Controller struct {
	getConfig   *query.GetConfig
	saveConfig  *command.SaveConfig
	applyConfig *command.ApplyConfig
}

// NewController creates the controller.
func NewController(getConfig *query.GetConfig, saveConfig *command.SaveConfig, applyConfig *command.ApplyConfig) *Controller {
	return &Controller{getConfig: getConfig, saveConfig: saveConfig, applyConfig: applyConfig}
}

// Get returns the stored settings (masked) or the first-run template.
func (controller *Controller) Get(req *handler.EmptyRequest) (dto.GetConfigResponse, error) {
	result, err := controller.getConfig.Handle(req.Ctx.Context())
	if err != nil {
		return dto.GetConfigResponse{}, errorpkg.ErrUnknown.Err().WithMessage("讀取設定失敗").WithCause(err)
	}
	return dto.GetConfigResponse{
		OK:          true,
		Source:      result.Source,
		Notice:      result.Notice,
		Config:      result.Config,
		Defaults:    result.Defaults,
		SecretHints: result.SecretHints,
	}, nil
}

// Put validates and stores the settings; a failed validation is answered with the field errors.
func (controller *Controller) Put(req *handler.BodyRequest[dto.SaveConfigRequest]) error {
	err := controller.saveConfig.Handle(req.Ctx.Context(), applicationdto.SaveConfigInput{
		Config:           req.Body.Config,
		HasHeartbeat:     req.Body.HasHeartbeat,
		HasAdviceEnabled: req.Body.HasAdviceEnabled,
	})
	var validationError *applicationdto.ValidationError
	switch {
	case err == nil:
		return req.Ctx.JSON(dto.OKResponse{OK: true})
	case errors.As(err, &validationError):
		return req.Ctx.Status(fiber.StatusBadRequest).JSON(dto.ErrorsResponse{OK: false, Errors: validationError.Fields})
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("寫入設定失敗").WithCause(err)
	}
}

// Apply switches the process to the stored settings; a rejected apply is still HTTP 200 with ok false.
func (controller *Controller) Apply(req *handler.EmptyRequest) (dto.ApplyResponse, error) {
	if err := controller.applyConfig.Handle(req.Ctx.Context()); err != nil {
		return dto.ApplyResponse{OK: false, Error: err.Error()}, nil
	}
	return dto.ApplyResponse{OK: true}, nil
}
