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

// Controller handles GET/PUT /settings/api/config, POST /settings/api/apply and POST /settings/api/setup/start.
type Controller struct {
	getConfig   *query.GetConfig
	saveConfig  *command.SaveConfig
	applyConfig *command.ApplyConfig
	startSetup  *command.StartSetup
}

// NewController creates the controller.
func NewController(getConfig *query.GetConfig, saveConfig *command.SaveConfig, applyConfig *command.ApplyConfig, startSetup *command.StartSetup) *Controller {
	return &Controller{getConfig: getConfig, saveConfig: saveConfig, applyConfig: applyConfig, startSetup: startSetup}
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
	err := controller.saveConfig.Handle(req.Ctx.Context(), saveInput(req.Body))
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

// Start stores and starts the first-run settings of setup mode; nothing is stored when Telegram refuses them. A
// rejected start is HTTP 200 with ok false; a failed validation is answered with the field errors.
func (controller *Controller) Start(req *handler.BodyRequest[dto.SaveConfigRequest]) error {
	port, err := controller.startSetup.Handle(req.Ctx.Context(), saveInput(req.Body))
	var validationError *applicationdto.ValidationError
	switch {
	case err == nil:
		return req.Ctx.JSON(dto.StartResponse{OK: true, MCPPort: port})
	case errors.As(err, &validationError):
		return req.Ctx.Status(fiber.StatusBadRequest).JSON(dto.ErrorsResponse{OK: false, Errors: validationError.Fields})
	default:
		return req.Ctx.JSON(dto.StartResponse{OK: false, Error: err.Error()})
	}
}

func saveInput(request dto.SaveConfigRequest) applicationdto.SaveConfigInput {
	return applicationdto.SaveConfigInput{
		Config:           request.Config,
		HasHeartbeat:     request.HasHeartbeat,
		HasShowTab:       request.HasShowTab,
		HasTodoSync:      request.HasTodoSync,
		HasAdviceAutoAsk: request.HasAdviceAutoAsk,
		HasHabitLearning: request.HasHabitLearning,
		HasCoworkerBot:   request.HasCoworkerBot,
		HasOwnerAliases:  request.HasOwnerAliases,
		HasAnalysisAgent: request.HasAnalysisAgent,
		HasMiniApp:       request.HasMiniApp,
		HasMCPGateway:    request.HasMCPGateway,
		HasAdviceEnabled: request.HasAdviceEnabled,
		HasDisplayName:   request.HasDisplayName,
	}
}

// Apply switches the process to the stored settings; a rejected apply is still HTTP 200 with ok false.
func (controller *Controller) Apply(req *handler.EmptyRequest) (dto.ApplyResponse, error) {
	if err := controller.applyConfig.Handle(req.Ctx.Context()); err != nil {
		return dto.ApplyResponse{OK: false, Error: err.Error()}, nil
	}
	return dto.ApplyResponse{OK: true}, nil
}
