package acp

import (
	"context"
	"slices"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// AgyProfile is the profile of the Antigravity CLI in ACP mode (agy acp).
type AgyProfile struct{}

const (
	agySkipPermissionsFlag = "--dangerously-skip-permissions"
	agyAgentModeID         = "agent"
)

var _ Profile = AgyProfile{}

// Name implements Profile.
func (AgyProfile) Name() settingsdomain.ProfileName { return settingsdomain.ProfileAgy }

// SpawnArgs appends --dangerously-skip-permissions in bypass mode unless the base arguments already carry it.
func (AgyProfile) SpawnArgs(base []string, mode domain.Mode) []string {
	args := slices.Clone(base)
	if mode == domain.ModeBypass && !slices.Contains(args, agySkipPermissionsFlag) {
		args = append(args, agySkipPermissionsFlag)
	}
	return args
}

// Authenticate implements Profile; agy has no authenticate step.
func (AgyProfile) Authenticate(context.Context, RPC) error { return nil }

// ApplyMode implements Profile; auto and bypass both use the agent mode.
func (AgyProfile) ApplyMode(ctx context.Context, rpc RPC, sessionID string, _ domain.Mode) error {
	return setSessionMode(ctx, rpc, sessionID, agyAgentModeID)
}

// Resume implements Profile with session/load.
func (AgyProfile) Resume(ctx context.Context, rpc RPC, sessionID string, params SessionParams) error {
	return resumeWith(ctx, rpc, methodLoadSession, sessionID, params)
}

// ApplyModelEffort implements Profile with config options.
func (AgyProfile) ApplyModelEffort(ctx context.Context, rpc RPC, sessionID string, model, effort *string) error {
	return setModelAndEffort(ctx, rpc, sessionID, model, effort)
}
