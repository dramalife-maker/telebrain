package supervisor

import (
	"context"
	"fmt"
)

type applyRequest struct {
	result chan error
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
	request := applyRequest{result: make(chan error, 1)}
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
