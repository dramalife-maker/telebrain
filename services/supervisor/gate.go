package supervisor

import (
	"context"
	"fmt"

	settingsdomain "telebrain/domain/settings"
)

type applyRequest struct {
	// unsaved is the settings the apply brings along, nil when it applies the stored ones.
	unsaved *unsavedSettings
	result  chan error
}

// unsavedSettings is a configuration that store has not written yet.
type unsavedSettings struct {
	config settingsdomain.Config
	store  func(context.Context) error
}

// ApplyGate carries apply requests from the settings API to the supervisor loop.
type ApplyGate struct {
	requests chan applyRequest
}

// NewApplyGate creates the gate.
func NewApplyGate() *ApplyGate {
	return &ApplyGate{requests: make(chan applyRequest)}
}

// Apply asks the supervisor to switch to the stored settings and waits for the verdict.
func (gate *ApplyGate) Apply(ctx context.Context) error {
	return gate.send(ctx, applyRequest{result: make(chan error, 1)})
}

// ApplyUnsaved asks setup mode to start config and waits for the verdict: store runs only after Telegram has accepted
// config. Running mode refuses it.
func (gate *ApplyGate) ApplyUnsaved(ctx context.Context, config settingsdomain.Config, store func(context.Context) error) error {
	return gate.send(ctx, applyRequest{unsaved: &unsavedSettings{config: config, store: store}, result: make(chan error, 1)})
}

func (gate *ApplyGate) send(ctx context.Context, request applyRequest) error {
	select {
	case gate.requests <- request:
	case <-ctx.Done():
		return fmt.Errorf("send apply request: %w", ctx.Err())
	}
	select {
	case err := <-request.result:
		return err
	case <-ctx.Done():
		return fmt.Errorf("wait for apply result: %w", ctx.Err())
	}
}
