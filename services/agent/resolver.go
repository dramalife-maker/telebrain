package agent

import (
	"context"
	"fmt"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
)

// Resolver builds the backend of an enabled agent from the saved settings.
type Resolver struct {
	repository settingsdomain.Repository
	registry   map[settingsdomain.ProfileName]backendFactory
}

var _ domain.Resolver = (*Resolver)(nil)

// NewResolver creates a resolver that reads the agents from repository on every call.
func NewResolver(repository settingsdomain.Repository) *Resolver {
	return &Resolver{repository: repository, registry: newRegistry()}
}

// Resolve implements domain.Resolver. The kind, command, arguments and environment come from the provider of the agent.
func (resolver *Resolver) Resolve(ctx context.Context, name string) (domain.Resolved, error) {
	result, err := resolver.repository.Load(ctx)
	if err != nil {
		return domain.Resolved{}, fmt.Errorf("load settings: %w", err)
	}
	config, isConfigured := result.Config.Agents[name]
	if result.State != settingsdomain.LoadStateLoaded || !isConfigured {
		return domain.Resolved{}, fmt.Errorf("找不到 agent %q", name)
	}
	if !config.Enabled {
		return domain.Resolved{}, fmt.Errorf("agent %q 已停用", name)
	}
	provider, found := result.Config.Provider(config.ProviderID)
	if !found {
		return domain.Resolved{}, fmt.Errorf("agent %q 指到不存在的 AI Provider", name)
	}
	factory, isRegistered := resolver.registry[provider.Kind]
	if !isRegistered {
		return domain.Resolved{}, fmt.Errorf("agent profile %q 尚未支援", provider.Kind)
	}
	return domain.Resolved{Backend: Logged(factory(provider.Launch()), name), Provider: provider.Name, Model: config.Model, Effort: config.Effort}, nil
}
