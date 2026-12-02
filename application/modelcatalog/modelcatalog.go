// Package modelcatalog holds the use cases of the model catalog of the agent profiles.
package modelcatalog

import (
	"context"
	"errors"
	"fmt"
	"sync"

	domain "telebrain/domain/modelcatalog"
)

// refreshFailedPrefix starts the notice of a refresh that failed.
const refreshFailedPrefix = "CLI 刷新失敗："

// Listing is the models of a profile; Notice says why the models of a CLI could not be refreshed.
type Listing struct {
	Profile string
	Models  []domain.Model
	Notice  *string
}

// ListModels lists the models of a profile.
type ListModels struct {
	repository domain.Repository
	reader     domain.CLIReader
	flights    flights
}

// NewListModels creates the query; reader reads the models of the CLI of a profile.
func NewListModels(repository domain.Repository, reader domain.CLIReader) *ListModels {
	return &ListModels{repository: repository, reader: reader}
}

// Handle lists the models. A profile other than claude-code is a CLI profile: when it has no stored model, or refresh
// is set, its models are read from its CLI and replace the stored cli models. A failed read leaves the stored models as
// they are and says why in the notice. A missing or unknown profile is a *domain.Rejection.
func (query *ListModels) Handle(ctx context.Context, profile string, refresh bool) (Listing, error) {
	if profile == "" {
		return Listing{}, &domain.Rejection{Message: "缺少 profile 參數"}
	}
	if !domain.IsKnownProfile(profile) {
		return Listing{}, &domain.Rejection{Message: "未知的 profile：" + profile}
	}
	listing := Listing{Profile: profile}
	models, err := query.repository.List(ctx, profile)
	if err != nil {
		return Listing{}, fmt.Errorf("list models: %w", err)
	}
	if profile != domain.ProfileClaudeCode && (len(models) == 0 || refresh) {
		err := query.flights.do(ctx, profile, func(detached context.Context) error { return query.refresh(detached, profile) })
		var failure *domain.RefreshFailure
		switch {
		case errors.As(err, &failure):
			notice := refreshFailedPrefix + failure.Reason
			listing.Notice = &notice
		case err != nil:
			return Listing{}, fmt.Errorf("refresh models of %s: %w", profile, err)
		default:
			if models, err = query.repository.List(ctx, profile); err != nil {
				return Listing{}, fmt.Errorf("list models: %w", err)
			}
		}
	}
	listing.Models = models
	return listing, nil
}

// refresh reads the models of the CLI and stores them. A CLI that lists no model is a failure; its answer is not
// stored, so a broken CLI cannot empty the catalog.
func (query *ListModels) refresh(ctx context.Context, profile string) error {
	models, err := query.reader.ReadModels(ctx, profile)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return &domain.RefreshFailure{Reason: "CLI 沒有列出任何模型"}
	}
	return query.repository.ReplaceCLIModels(ctx, profile, models)
}

// flights lets one run per key work at a time: a caller that arrives while a run is in flight waits for it and gets its
// result.
type flights struct {
	mutex   sync.Mutex
	running map[string]*flight
}

type flight struct {
	done chan struct{}
	err  error
	// waiters is the number of callers that joined the run.
	waiters int
}

// do runs work unless a run for key is in flight, and returns the error of that run. The run does not end when the
// caller that started it gives up: work gets a context without its cancellation. A caller that stops waiting gets its
// own context error.
func (group *flights) do(ctx context.Context, key string, work func(ctx context.Context) error) error {
	group.mutex.Lock()
	if running, isRunning := group.running[key]; isRunning {
		running.waiters++
		group.mutex.Unlock()
		select {
		case <-running.done:
			return running.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if group.running == nil {
		group.running = map[string]*flight{}
	}
	started := &flight{done: make(chan struct{})}
	group.running[key] = started
	group.mutex.Unlock()

	go func() {
		started.err = work(context.WithoutCancel(ctx))
		group.mutex.Lock()
		delete(group.running, key)
		group.mutex.Unlock()
		close(started.done)
	}()
	select {
	case <-started.done:
		return started.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ToggleModel switches a model on or off.
type ToggleModel struct {
	repository domain.Repository
}

// NewToggleModel creates the command.
func NewToggleModel(repository domain.Repository) *ToggleModel {
	return &ToggleModel{repository: repository}
}

// Handle switches the model. An unknown profile and an empty model id are a *domain.Rejection, and so is a model that
// is not in the catalog, with NotFound set.
func (command *ToggleModel) Handle(ctx context.Context, profile, modelID string, enabled bool) error {
	if !domain.IsKnownProfile(profile) {
		return &domain.Rejection{Message: "未知的 profile：" + profile}
	}
	if modelID == "" {
		return &domain.Rejection{Message: "model_id 不可為空"}
	}
	found, err := command.repository.SetEnabled(ctx, profile, modelID, enabled)
	if err != nil {
		return fmt.Errorf("switch model: %w", err)
	}
	if !found {
		return &domain.Rejection{Message: "找不到該模型", NotFound: true}
	}
	return nil
}
