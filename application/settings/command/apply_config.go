package command

import (
	"context"
	"fmt"
)

// Applier switches the process to the stored settings.
type Applier interface {
	// Apply returns an error when the stored settings cannot start the runtime.
	Apply(ctx context.Context) error
}

// ApplyConfig applies the stored settings.
type ApplyConfig struct {
	applier Applier
}

// NewApplyConfig creates the command.
func NewApplyConfig(applier Applier) *ApplyConfig {
	return &ApplyConfig{applier: applier}
}

// Handle applies the stored settings.
func (command *ApplyConfig) Handle(ctx context.Context) error {
	if err := command.applier.Apply(ctx); err != nil {
		return fmt.Errorf("apply settings: %w", err)
	}
	return nil
}
