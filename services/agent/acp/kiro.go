package acp

import (
	"context"
	"slices"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// KiroProfile is the profile of the Kiro CLI in ACP mode (kiro-cli acp). The CLI takes its model and effort as
// arguments when it starts, and has one session mode for every run.
type KiroProfile struct{}

const (
	kiroTrustAllToolsFlag = "--trust-all-tools"
	kiroModeID            = "kiro_default"
)

var (
	_ Profile      = KiroProfile{}
	_ ModelSpawner = KiroProfile{}
	_ GateEnforcer = KiroProfile{}
)

// Name implements Profile.
func (KiroProfile) Name() settingsdomain.ProfileName { return settingsdomain.ProfileKiro }

// SpawnArgs appends --trust-all-tools in every mode unless the base arguments already carry it: the CLI has no policy
// of its own for the auto mode.
func (KiroProfile) SpawnArgs(base []string, _ domain.Mode) []string {
	args := slices.Clone(base)
	if !slices.Contains(args, kiroTrustAllToolsFlag) {
		args = append(args, kiroTrustAllToolsFlag)
	}
	return args
}

// EnforcesPermissionGate implements GateEnforcer: --trust-all-tools lets the CLI run tools without asking, and a real
// kiro asking anyway has not been confirmed (task 3.1 of go-draft-suggest-kiro).
func (KiroProfile) EnforcesPermissionGate() bool { return false }

// SpawnModelArgs implements ModelSpawner with --model and --effort.
func (KiroProfile) SpawnModelArgs(args []string, model, effort *string) []string {
	args = slices.Clone(args)
	if model != nil {
		args = append(args, "--model", *model)
	}
	if effort != nil {
		args = append(args, "--effort", *effort)
	}
	return args
}

// Authenticate implements Profile; kiro has no authenticate step.
func (KiroProfile) Authenticate(context.Context, RPC) error { return nil }

// ApplyMode implements Profile; auto and bypass both use the kiro_default mode.
func (KiroProfile) ApplyMode(ctx context.Context, rpc RPC, sessionID string, _ domain.Mode) error {
	return setSessionMode(ctx, rpc, sessionID, kiroModeID)
}

// Resume implements Profile with session/load.
func (KiroProfile) Resume(ctx context.Context, rpc RPC, sessionID string, params SessionParams) error {
	return resumeWith(ctx, rpc, methodLoadSession, sessionID, params)
}

// ApplyModelEffort implements Profile; the model and effort were given when the CLI started.
func (KiroProfile) ApplyModelEffort(context.Context, RPC, string, *string, *string) error { return nil }
