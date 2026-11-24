package scheduler

import (
	"context"
	"sync"
)

// Executor is the handle schedule_execute holds on the scheduler that is running; there is none before the
// settings are applied.
type Executor struct {
	mutex  sync.Mutex
	active *Scheduler
}

// NewExecutor creates an executor with no scheduler.
func NewExecutor() *Executor { return &Executor{} }

// Attach makes scheduler the one ExecuteNow uses; the returned function detaches it again.
func (executor *Executor) Attach(scheduler *Scheduler) (detach func()) {
	executor.mutex.Lock()
	executor.active = scheduler
	executor.mutex.Unlock()
	return func() {
		executor.mutex.Lock()
		defer executor.mutex.Unlock()
		if executor.active == scheduler {
			executor.active = nil
		}
	}
}

// ExecuteNow runs the schedule on the attached scheduler, or says there is none.
func (executor *Executor) ExecuteNow(ctx context.Context, id int64) string {
	executor.mutex.Lock()
	active := executor.active
	executor.mutex.Unlock()
	if active == nil {
		return "錯誤：排程執行器未就緒。"
	}
	return active.ExecuteNow(ctx, id)
}

// Service starts and stops the scheduler of the running configuration.
type Service struct {
	deps     Dependencies
	executor *Executor
}

// NewService creates the service.
func NewService(deps Dependencies, executor *Executor) *Service {
	return &Service{deps: deps, executor: executor}
}

// Start runs a scheduler in the background and attaches it to the executor. The returned function detaches and
// stops it and waits for the run in progress; the scheduler also stops with parent.
func (service *Service) Start(parent context.Context, options Options) (stop func()) {
	scheduler := New(service.deps, options)
	detach := service.executor.Attach(scheduler)
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		scheduler.Run(ctx)
	}()
	return func() {
		detach()
		cancel()
		<-done
	}
}
