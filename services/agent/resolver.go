package agent

import (
	"context"
	"fmt"

	domain "telebrain/domain/agent"
	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/usage"
)

// Resolver builds the backend of an enabled agent from the saved settings.
type Resolver struct {
	repository settingsdomain.Repository
	recorder   usage.Recorder
	registry   map[settingsdomain.ProfileName]backendFactory
}

var _ domain.Resolver = (*Resolver)(nil)

// NewResolver creates a resolver that reads the agents from repository on every call; every turn of a resolved backend is
// given to recorder, which may be nil.
func NewResolver(repository settingsdomain.Repository, recorder usage.Recorder) *Resolver {
	return &Resolver{repository: repository, recorder: recorder, registry: newRegistry()}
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
	return domain.Resolved{Backend: Logged(factory(provider.Launch()), name, resolver.recorder), Provider: provider.Name, Model: config.Model, Effort: config.Effort}, nil
}

// claudeProvider is the AI Provider with the id when its kind is claude-code; the error wraps
// domain.ErrProviderUnusable and names the provider otherwise.
func (resolver *Resolver) claudeProvider(ctx context.Context, id int64) (settingsdomain.ProviderConfig, error) {
	result, err := resolver.repository.Load(ctx)
	if err != nil {
		return settingsdomain.ProviderConfig{}, fmt.Errorf("load settings: %w", err)
	}
	if result.State != settingsdomain.LoadStateLoaded {
		return settingsdomain.ProviderConfig{}, fmt.Errorf("load settings: 設定尚未載入")
	}
	provider, found := result.Config.Provider(id)
	if !found {
		return settingsdomain.ProviderConfig{}, fmt.Errorf("%w：AI Provider #%d 不存在，請重新選擇", domain.ErrProviderUnusable, id)
	}
	if provider.Kind != settingsdomain.ProfileClaudeCode {
		return settingsdomain.ProviderConfig{}, fmt.Errorf("%w：AI Provider「%s」的類型是 %s，這裡只能用 claude-code，請重新選擇", domain.ErrProviderUnusable, provider.Name, provider.Kind)
	}
	return provider, nil
}

// CheckProvider tells whether the AI Provider with the id exists and is of kind claude-code.
func (resolver *Resolver) CheckProvider(ctx context.Context, id int64) error {
	_, err := resolver.claudeProvider(ctx, id)
	return err
}

// ResolveProvider builds the backend of the AI Provider with the id, of kind claude-code, with no agent in between: the
// launch is the one of the provider and the turns are recorded under the name of the provider. Its model and effort are
// nil, for the caller to set.
func (resolver *Resolver) ResolveProvider(ctx context.Context, id int64) (domain.Resolved, error) {
	provider, err := resolver.claudeProvider(ctx, id)
	if err != nil {
		return domain.Resolved{}, err
	}
	factory, isRegistered := resolver.registry[provider.Kind]
	if !isRegistered {
		return domain.Resolved{}, fmt.Errorf("agent profile %q 尚未支援", provider.Kind)
	}
	return domain.Resolved{Backend: Logged(factory(provider.Launch()), provider.Name, resolver.recorder), Provider: provider.Name}, nil
}
