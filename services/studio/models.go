package studio

import (
	"context"
	"fmt"
	"slices"

	"telebrain/domain/agent"
	"telebrain/domain/modelcatalog"
)

// CatalogModels allows the models the catalog has enabled for claude-code and the efforts that may reach a command line.
type CatalogModels struct {
	Catalog modelcatalog.Repository
}

var _ ModelRules = CatalogModels{}

// Check implements ModelRules; the error names the value it refuses.
func (rules CatalogModels) Check(ctx context.Context, model, effort *string) error {
	if effort != nil && *effort != "" && !agent.ValidModelValue(*effort) {
		return fmt.Errorf("effort %q 不合格：%s", *effort, agent.ModelValueRule)
	}
	if model == nil || *model == "" {
		return nil
	}
	models, err := rules.Catalog.List(ctx, modelcatalog.ProfileClaudeCode)
	if err != nil {
		return fmt.Errorf("讀不到模型清單：%w", err)
	}
	if !slices.ContainsFunc(models, func(entry modelcatalog.Model) bool { return entry.Enabled && entry.ID == *model }) {
		return fmt.Errorf("模型 %q 不在已啟用的 claude-code 模型裡", *model)
	}
	return nil
}
