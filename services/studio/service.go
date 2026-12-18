package studio

import (
	"context"
	"sync"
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
