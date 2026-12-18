package studio

import (
	"context"
	"sync"

	"telebrain/domain/studio"
)

// Service starts and stops the manager of the running configuration and hands out the one that runs.
type Service struct {
	deps Dependencies

	mutex  sync.Mutex
	active *Manager
}

// NewService creates the service.
func NewService(deps Dependencies) *Service { return &Service{deps: deps} }

// Start runs a manager of options in the background. The returned function detaches and stops it; the manager also
// stops with parent.
func (service *Service) Start(parent context.Context, options Options) (stop func()) {
	manager := NewManager(service.deps, options)
	stopManager := manager.Start(parent)
	service.mutex.Lock()
	service.active = manager
	service.mutex.Unlock()
	return func() {
		service.mutex.Lock()
		if service.active == manager {
			service.active = nil
		}
		service.mutex.Unlock()
		stopManager()
	}
}

// Active is the manager that runs; false before the settings are applied and after they are removed.
func (service *Service) Active() (*Manager, bool) {
	service.mutex.Lock()
	defer service.mutex.Unlock()
	return service.active, service.active != nil
}

// CreateStudio is Manager.CreateStudio of the manager that runs; ErrNotRunning when there is none.
func (service *Service) CreateStudio(ctx context.Context, draft studio.Draft) (studio.Studio, error) {
	manager, ok := service.Active()
	if !ok {
		return studio.Studio{}, ErrNotRunning
	}
	return manager.CreateStudio(ctx, draft)
}

// UpdateStudio is Manager.UpdateStudio of the manager that runs; ErrNotRunning when there is none.
func (service *Service) UpdateStudio(ctx context.Context, id int64, edit studio.Edit) (studio.Studio, error) {
	manager, ok := service.Active()
	if !ok {
		return studio.Studio{}, ErrNotRunning
	}
	return manager.UpdateStudio(ctx, id, edit)
}

// Assign is Manager.Assign of the manager that runs; ErrNotRunning when there is none.
func (service *Service) Assign(ctx context.Context, studioID int64, taskText string) (studio.Session, error) {
	manager, ok := service.Active()
	if !ok {
		return studio.Session{}, ErrNotRunning
	}
	return manager.Assign(ctx, studioID, taskText)
}

// Stop is Manager.Stop of the manager that runs; ErrNotRunning when there is none.
func (service *Service) Stop(ctx context.Context, sessionID int64) (bool, error) {
	manager, ok := service.Active()
	if !ok {
		return false, ErrNotRunning
	}
	return manager.Stop(ctx, sessionID)
}
