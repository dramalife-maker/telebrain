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

// OwnerMessage is Manager.OwnerMessage of the manager that runs; ErrNotRunning when there is none.
func (service *Service) OwnerMessage(ctx context.Context, studioID int64, body string) (studio.Message, error) {
	return withManager(service, func(manager *Manager) (studio.Message, error) { return manager.OwnerMessage(ctx, studioID, body) })
}

// SetPaused is Manager.SetPaused of the manager that runs; ErrNotRunning when there is none.
func (service *Service) SetPaused(ctx context.Context, studioID int64, paused bool) (studio.Studio, error) {
	return withManager(service, func(manager *Manager) (studio.Studio, error) { return manager.SetPaused(ctx, studioID, paused) })
}

// RestartPM is Manager.RestartPM of the manager that runs; ErrNotRunning when there is none.
func (service *Service) RestartPM(ctx context.Context, studioID int64) (bool, error) {
	return withManager(service, func(manager *Manager) (bool, error) { return manager.RestartPM(ctx, studioID) })
}

// RestartPMsOfProviders is Manager.RestartPMsOfProviders of the manager that runs; ErrNotRunning when there is none.
func (service *Service) RestartPMsOfProviders(ctx context.Context, providerIDs map[int64]bool) ([]int64, error) {
	return withManager(service, func(manager *Manager) ([]int64, error) { return manager.RestartPMsOfProviders(ctx, providerIDs) })
}

// Answer is Manager.Answer of the manager that runs; ErrNotRunning when there is none.
func (service *Service) Answer(ctx context.Context, taskID int64, choice int) (studio.Task, error) {
	return withManager(service, func(manager *Manager) (studio.Task, error) { return manager.Answer(ctx, taskID, choice) })
}

// OwnerToTask is Manager.OwnerToTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) OwnerToTask(ctx context.Context, taskID int64, text string) (studio.Task, error) {
	return withManager(service, func(manager *Manager) (studio.Task, error) { return manager.OwnerToTask(ctx, taskID, text) })
}

// AnswerDecision is Manager.AnswerDecision of the manager that runs; ErrNotRunning when there is none.
func (service *Service) AnswerDecision(ctx context.Context, id int64, answer studio.DecisionAnswer) (studio.Task, error) {
	return withManager(service, func(manager *Manager) (studio.Task, error) { return manager.AnswerDecision(ctx, id, answer) })
}

// RenameTask is Manager.RenameTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) RenameTask(ctx context.Context, taskID int64, title string) (studio.Task, error) {
	return withManager(service, func(manager *Manager) (studio.Task, error) { return manager.RenameTask(ctx, taskID, title) })
}

// ResumeTask is Manager.ResumeTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) ResumeTask(ctx context.Context, taskID int64) (studio.Task, error) {
	manager, ok := service.Active()
	if !ok {
		return studio.Task{}, ErrNotRunning
	}
	return manager.ResumeTask(ctx, taskID)
}

// CompleteTask is Manager.CompleteTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) CompleteTask(ctx context.Context, taskID int64) (studio.Task, error) {
	return withManager(service, func(manager *Manager) (studio.Task, error) { return manager.CompleteTask(ctx, taskID) })
}

// StopTask is Manager.StopTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) StopTask(ctx context.Context, taskID int64) (bool, error) {
	return withManager(service, func(manager *Manager) (bool, error) { return manager.StopTask(ctx, taskID) })
}

// DeleteTask is Manager.DeleteTask of the manager that runs; ErrNotRunning when there is none.
func (service *Service) DeleteTask(ctx context.Context, taskID int64) error {
	_, err := withManager(service, func(manager *Manager) (struct{}, error) { return struct{}{}, manager.DeleteTask(ctx, taskID) })
	return err
}

func withManager[T any](service *Service, call func(*Manager) (T, error)) (T, error) {
	manager, ok := service.Active()
	if !ok {
		var zero T
		return zero, ErrNotRunning
	}
	return call(manager)
}
