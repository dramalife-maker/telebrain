package setup

import (
	"errors"
	"strings"

	settingscommand "telebrain/application/settings/command"
	settingsdto "telebrain/application/settings/dto"
	"telebrain/controllers/handler"
	settingsdomain "telebrain/domain/settings"

	"github.com/gofiber/fiber/v3"
)

const (
	inboxFieldsRequiredMessage = "dm_whitelist、group_whitelist、advice_enabled 皆必填"
	inboxNoSettingsMessage     = "尚未完成首次設定"
)

// SaveInboxRequest is the body of PUT /settings/api/setup/inbox. Every field is required; an empty list clears the
// whitelist.
type SaveInboxRequest struct {
	DMWhitelist    []settingsdomain.InboxWhitelistEntry `json:"dm_whitelist"`
	GroupWhitelist []settingsdomain.InboxWhitelistEntry `json:"group_whitelist"`
	AdviceEnabled  *bool                                `json:"advice_enabled"`
}

// SaveInboxResponse is the body of a successful PUT /settings/api/setup/inbox.
type SaveInboxResponse struct {
	OK bool `json:"ok"`
}

// SaveInbox stores the inbox whitelists and the proactive advice switch.
func (controller *Controller) SaveInbox(req *handler.BodyRequest[SaveInboxRequest]) error {
	body := req.Body
	if body.DMWhitelist == nil || body.GroupWhitelist == nil || body.AdviceEnabled == nil {
		return req.Ctx.Status(fiber.StatusBadRequest).JSON(FailureResponse{Error: inboxFieldsRequiredMessage})
	}
	err := controller.inbox.Handle(req.Ctx.Context(), settingscommand.InboxWatch{DMs: body.DMWhitelist, Groups: body.GroupWhitelist, AdviceEnabled: *body.AdviceEnabled})
	var validation *settingsdto.ValidationError
	switch {
	case err == nil:
		return req.Ctx.JSON(SaveInboxResponse{OK: true})
	case errors.As(err, &validation):
		messages := make([]string, 0, len(validation.Fields))
		for _, field := range validation.Fields {
			messages = append(messages, field.Message)
		}
		return req.Ctx.Status(fiber.StatusBadRequest).JSON(FailureResponse{Error: strings.Join(messages, "；")})
	case errors.Is(err, settingscommand.ErrNoStoredSettings):
		return req.Ctx.Status(fiber.StatusConflict).JSON(FailureResponse{Error: inboxNoSettingsMessage})
	default:
		return err
	}
}
