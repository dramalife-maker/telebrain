// Package modelcatalog holds the use cases of the model catalog of the agent profiles.
package modelcatalog

import (
	"context"
	"fmt"

	domain "telebrain/domain/modelcatalog"
)

// CLIRefreshUnavailable is the notice of a profile whose models are read from its CLI: that read is not part of this
// implementation, so the models listed are the ones already stored.
const CLIRefreshUnavailable = "CLI 刷新失敗：尚未支援從 CLI 取得模型清單"

// Listing is the models of a profile; Notice says why the models of a CLI could not be refreshed.
type Listing struct {
	Profile string
	Models  []domain.Model
	Notice  *string
}

// ListModels lists the models of a profile.
type ListModels struct {
	repository domain.Repository
}

// NewListModels creates the query.
func NewListModels(repository domain.Repository) *ListModels {
	return &ListModels{repository: repository}
}

// Handle lists the stored models. A profile other than claude-code is a CLI profile: when it has no stored model, or
// refresh is set, the notice says the models of its CLI cannot be read. A missing or unknown profile is a
// *domain.Rejection.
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
		notice := CLIRefreshUnavailable
		listing.Notice = &notice
	}
	listing.Models = models
	return listing, nil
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
