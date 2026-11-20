// Package settings serves the settings API.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"telebrain/application/settings/command"
	"telebrain/application/settings/dto"
	"telebrain/application/settings/query"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v2"
)

const generalField = "general"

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
func (controller *Controller) Get(ctx *fiber.Ctx) error {
	result, err := controller.getConfig.Handle(ctx.UserContext())
	if err != nil {
		return respondFieldErrors(ctx, http.StatusInternalServerError, generalField, err.Error())
	}
	return ctx.JSON(fiber.Map{
		"ok":           true,
		"source":       result.Source,
		"notice":       result.Notice,
		"config":       result.Config,
		"defaults":     result.Defaults,
		"secret_hints": result.SecretHints,
	})
}

// Put validates and stores the settings.
func (controller *Controller) Put(ctx *fiber.Ctx) error {
	// 1. 解析請求本文
	input, err := parseSaveInput(ctx.Body())
	if err != nil {
		return respondFieldErrors(ctx, http.StatusBadRequest, generalField, fmt.Sprintf("設定內容無法解析：%v", err))
	}

	// 2. 儲存並對應錯誤
	err = controller.saveConfig.Handle(ctx.UserContext(), input)
	var validationError *dto.ValidationError
	switch {
	case err == nil:
		return ctx.JSON(fiber.Map{"ok": true})
	case errors.As(err, &validationError):
		return ctx.Status(http.StatusBadRequest).JSON(fiber.Map{"ok": false, "errors": validationError.Fields})
	default:
		slog.ErrorContext(ctx.UserContext(), "save settings failed", "error", err)
		return respondFieldErrors(ctx, http.StatusInternalServerError, generalField, err.Error())
	}
}

// Apply switches the process to the stored settings.
func (controller *Controller) Apply(ctx *fiber.Ctx) error {
	if err := controller.applyConfig.Handle(ctx.UserContext()); err != nil {
		return ctx.JSON(fiber.Map{"ok": false, "error": err.Error()})
	}
	return ctx.JSON(fiber.Map{"ok": true})
}

// parseSaveInput decodes the request body; the read-only "defaults" key is dropped.
func parseSaveInput(body []byte) (dto.SaveConfigInput, error) {
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(body, &sections); err != nil {
		return dto.SaveConfigInput{}, err
	}
	delete(sections, "defaults")

	input := dto.SaveConfigInput{}
	_, input.HasHeartbeat = sections["heartbeat"]
	if rawInbox, hasInbox := sections["inbox"]; hasInbox {
		var inboxFields map[string]json.RawMessage
		if err := json.Unmarshal(rawInbox, &inboxFields); err == nil {
			_, input.HasAdviceEnabled = inboxFields["advice_enabled"]
		}
	}

	filtered, err := json.Marshal(sections)
	if err != nil {
		return dto.SaveConfigInput{}, err
	}
	var config settingsdomain.Config
	if err := json.Unmarshal(filtered, &config); err != nil {
		return dto.SaveConfigInput{}, err
	}
	input.Config = config
	return input, nil
}

func respondFieldErrors(ctx *fiber.Ctx, status int, field, message string) error {
	return ctx.Status(status).JSON(fiber.Map{
		"ok":     false,
		"errors": []settingsdomain.FieldError{{Field: field, Message: message}},
	})
}
