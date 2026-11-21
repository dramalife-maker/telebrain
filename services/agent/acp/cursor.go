package acp

import (
	"context"
	"fmt"
	"slices"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// CursorProfile is the profile of the Cursor CLI in ACP mode (agent acp).
type CursorProfile struct{}

const (
	cursorForceFlag    = "--force"
	cursorLoginMethod  = "cursor_login"
	cursorAgentModeID  = "agent"
	methodAuthenticate = "authenticate"
	methodLoadSession  = "session/load"
)

var _ Profile = CursorProfile{}

type authenticateParams struct {
	MethodID string `json:"methodId"`
}

// Name implements Profile.
func (CursorProfile) Name() settingsdomain.ProfileName { return settingsdomain.ProfileCursor }

// SpawnArgs puts --force first in bypass mode unless the base arguments already carry it.
func (CursorProfile) SpawnArgs(base []string, mode domain.Mode) []string {
	if mode == domain.ModeBypass && !slices.Contains(base, cursorForceFlag) {
		return append([]string{cursorForceFlag}, base...)
	}
	return slices.Clone(base)
}

// Authenticate implements Profile with the cursor_login method.
func (CursorProfile) Authenticate(ctx context.Context, rpc RPC) error {
	if err := rpc.Call(ctx, methodAuthenticate, authenticateParams{MethodID: cursorLoginMethod}, nil); err != nil {
		return fmt.Errorf("authenticate with %s: %w", cursorLoginMethod, err)
	}
	return nil
}

// ApplyMode implements Profile; auto and bypass both use the agent mode.
func (CursorProfile) ApplyMode(ctx context.Context, rpc RPC, sessionID string, _ domain.Mode) error {
	return setSessionMode(ctx, rpc, sessionID, cursorAgentModeID)
}

// Resume implements Profile with session/load.
func (CursorProfile) Resume(ctx context.Context, rpc RPC, sessionID string, params SessionParams) error {
	return resumeWith(ctx, rpc, methodLoadSession, sessionID, params)
}

// ApplyModelEffort implements Profile with config options.
func (CursorProfile) ApplyModelEffort(ctx context.Context, rpc RPC, sessionID string, model, effort *string) error {
	return setModelAndEffort(ctx, rpc, sessionID, model, effort)
}
