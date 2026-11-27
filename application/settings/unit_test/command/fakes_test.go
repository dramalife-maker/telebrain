package command_test

import (
	"context"

	settingsdomain "telebrain/domain/settings"
)

// memoryRepository is an in-memory settings.Repository.
type memoryRepository struct {
	result settingsdomain.LoadResult
	saved  *settingsdomain.Config
}

func (repository *memoryRepository) Load(context.Context) (settingsdomain.LoadResult, error) {
	return repository.result, nil
}

func (repository *memoryRepository) Save(_ context.Context, config settingsdomain.Config) error {
	repository.saved = &config
	repository.result = settingsdomain.LoadResult{State: settingsdomain.LoadStateLoaded, Config: config}
	return nil
}

// fakeRuntime is a command.Runtime with a configurable port state.
type fakeRuntime struct {
	boundPort  *uint16
	isPortFree bool
	// busy are ports that cannot be bound although isPortFree.
	busy         map[uint16]bool
	pendingCount int
}

func (runtime *fakeRuntime) BoundPort() *uint16 { return runtime.boundPort }
func (runtime *fakeRuntime) IsPortAvailable(port uint16) bool {
	return runtime.isPortFree && !runtime.busy[port]
}
func (runtime *fakeRuntime) MarkPendingApply() { runtime.pendingCount++ }
