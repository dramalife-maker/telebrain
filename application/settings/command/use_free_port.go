package command

import (
	"context"
	"errors"
	"fmt"

	runtimedomain "telebrain/domain/runtime"
	settingsdomain "telebrain/domain/settings"
	"telebrain/entity"
)

// Failures of UseFreePort that the operator can act on.
var (
	// ErrNoPortConflict is asking for another port while setup mode is not caused by a port that cannot be bound.
	ErrNoPortConflict = errors.New("setup mode is not caused by a port conflict")
	// ErrNoFreePort is a first-start range without a port that can be bound.
	ErrNoFreePort = errors.New("no port of the first-start range can be bound")
)

// UseFreePort moves the stored MCP port away from the one that kept the runtime from starting, and applies it.
type UseFreePort struct {
	repository settingsdomain.Repository
	runtime    Runtime
	status     runtimedomain.StatusProvider
	applier    Applier
}

// NewUseFreePort creates the command.
func NewUseFreePort(repository settingsdomain.Repository, runtime Runtime, status runtimedomain.StatusProvider, applier Applier) *UseFreePort {
	return &UseFreePort{repository: repository, runtime: runtime, status: status, applier: applier}
}

// Handle stores the first free port of the first-start range and applies the settings; it returns the stored port.
// An apply that is rejected is returned as an error although the port is already stored.
func (command *UseFreePort) Handle(ctx context.Context) (uint16, error) {
	if snapshot := command.status.Snapshot(); snapshot.Mode != entity.ModeSetup || snapshot.OccupiedPort == nil {
		return 0, ErrNoPortConflict
	}
	stored, err := command.repository.Load(ctx)
	if err != nil {
		return 0, fmt.Errorf("load stored settings: %w", err)
	}
	if stored.State != settingsdomain.LoadStateLoaded {
		return 0, ErrNoPortConflict
	}
	config := stored.Config
	port, found := settingsdomain.FirstFreePort(func(port uint16) bool {
		return !config.IsOtherListenerPort(port) && command.runtime.IsPortAvailable(port)
	})
	if !found {
		return 0, ErrNoFreePort
	}
	config.MCP.Port = port
	if err := command.repository.Save(ctx, config); err != nil {
		return 0, fmt.Errorf("save settings: %w", err)
	}
	command.runtime.MarkPendingApply()
	if err := command.applier.Apply(ctx); err != nil {
		return 0, fmt.Errorf("apply settings: %w", err)
	}
	return port, nil
}
