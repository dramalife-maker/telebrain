// Package setup serves the first-run setup helpers of the console.
package setup

import (
	"errors"

	settingscommand "telebrain/application/settings/command"
	settingsquery "telebrain/application/settings/query"
	"telebrain/controllers/handler"
	settingsdomain "telebrain/domain/settings"

	errorpkg "pkg/error"
)

// Controller handles /settings/api/setup.
type Controller struct {
	profiles  *settingsquery.ListBrainProfiles
	handshake *settingsquery.GetBrainHandshake
	chats     *settingsquery.ListSetupChats
	freePort  *settingscommand.UseFreePort
	inbox     *settingscommand.SaveInboxWatch
	names     *settingsquery.GetAssistantName
	accounts  *settingsquery.ListClaudeAccounts
}

// NewController creates the controller.
func NewController(profiles *settingsquery.ListBrainProfiles, handshake *settingsquery.GetBrainHandshake, chats *settingsquery.ListSetupChats, freePort *settingscommand.UseFreePort, inbox *settingscommand.SaveInboxWatch, names *settingsquery.GetAssistantName, accounts *settingsquery.ListClaudeAccounts) *Controller {
	return &Controller{profiles: profiles, handshake: handshake, chats: chats, freePort: freePort, inbox: inbox, names: names, accounts: accounts}
}

// Profile is one brain of the list.
type Profile struct {
	Profile        settingsdomain.ProfileName `json:"profile"`
	Command        string                     `json:"command"`
	Installed      bool                       `json:"installed"`
	InboxSupported bool                       `json:"inbox_supported"`
}

// ListResponse is the body of GET /settings/api/setup/agents.
type ListResponse struct {
	OK     bool      `json:"ok"`
	Agents []Profile `json:"agents"`
}

// List lists the brain profiles; no CLI is started.
func (controller *Controller) List(req *handler.EmptyRequest) (ListResponse, error) {
	detected := controller.profiles.Handle(req.Ctx.Context())
	agents := make([]Profile, 0, len(detected))
	for _, found := range detected {
		agents = append(agents, Profile{Profile: found.Profile, Command: found.Command, Installed: found.Installed, InboxSupported: found.SupportsInbox})
	}
	return ListResponse{OK: true, Agents: agents}, nil
}

// ClaudeAccountsResponse is the body of GET /settings/api/setup/claude-accounts: the account of each claude-code provider.
type ClaudeAccountsResponse struct {
	OK       bool                           `json:"ok"`
	Accounts []settingsdomain.ClaudeAccount `json:"accounts"`
}

// ClaudeAccounts reads the state, email and plan of each claude-code provider from its account folder; no process is
// started and no token is returned.
func (controller *Controller) ClaudeAccounts(req *handler.EmptyRequest) (ClaudeAccountsResponse, error) {
	accounts, err := controller.accounts.Handle(req.Ctx.Context())
	if err != nil {
		return ClaudeAccountsResponse{}, errorpkg.ErrUnknown.Err().WithMessage("讀不到 Claude 帳號狀態").WithCause(err)
	}
	return ClaudeAccountsResponse{OK: true, Accounts: accounts}, nil
}

// CheckRequest is the body of POST /settings/api/setup/agents/check.
type CheckRequest struct {
	Profile string `json:"profile"`
}

// CheckResponse is the body of POST /settings/api/setup/agents/check; Reason is set when Passed is false.
type CheckResponse struct {
	OK     bool    `json:"ok"`
	Passed bool    `json:"passed"`
	Reason *string `json:"reason"`
}

// Check runs the handshake of one profile. A handshake that fails is a normal answer with the reason; only a
// profile that cannot be a brain is a bad request.
func (controller *Controller) Check(req *handler.BodyRequest[CheckRequest]) error {
	if req.Body.Profile == "" {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("請提供 profile")
	}
	err := controller.handshake.Handle(req.Ctx.Context(), settingsdomain.ProfileName(req.Body.Profile))
	if errors.Is(err, settingsdomain.ErrUnknownBrainProfile) {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("不支援的%s profile：%s", controller.names.Handle(req.Ctx.Context()), req.Body.Profile).WithCause(err)
	}
	response := CheckResponse{OK: true, Passed: err == nil}
	if err != nil {
		reason := err.Error()
		response.Reason = &reason
	}
	return req.Ctx.JSON(response)
}
