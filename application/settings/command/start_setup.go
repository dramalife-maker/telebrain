package command

import (
	"context"

	"telebrain/application/settings/dto"
	settingsdomain "telebrain/domain/settings"
)

// SetupApplier starts running mode on settings that are not stored yet.
type SetupApplier interface {
	// ApplyUnsaved calls store only after it has accepted config; its error is shown to the operator.
	ApplyUnsaved(ctx context.Context, config settingsdomain.Config, store func(context.Context) error) error
}

// StartSetup stores the first-run settings and starts them.
type StartSetup struct {
	save    *SaveConfig
	applier SetupApplier
}

// NewStartSetup creates the command.
func NewStartSetup(save *SaveConfig, applier SetupApplier) *StartSetup {
	return &StartSetup{save: save, applier: applier}
}

// Handle merges and validates the request, then has the applier accept it before it is stored; it returns the MCP port
// of the stored settings. A validation failure is returned as *dto.ValidationError. The error of the applier must be
// returned unwrapped: the setup page shows its text.
func (command *StartSetup) Handle(ctx context.Context, input dto.SaveConfigInput) (uint16, error) {
	pending, err := command.save.prepare(ctx, input)
	if err != nil {
		return 0, err
	}
	if err := command.applier.ApplyUnsaved(ctx, pending.config, func(ctx context.Context) error {
		return command.save.commit(ctx, pending)
	}); err != nil {
		return 0, err
	}
	return pending.config.MCP.Port, nil
}
