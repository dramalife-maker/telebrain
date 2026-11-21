package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"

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

// Resolve implements domain.Resolver. The command and arguments fall back to the profile defaults of the settings domain.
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
	factory, isRegistered := resolver.registry[config.Profile]
	if !isRegistered {
		return domain.Resolved{}, fmt.Errorf("agent profile %q 尚未支援", config.Profile)
	}
	defaultCommand, defaultArgs := settingsdomain.ProfileDefaults(config.Profile)
	command := strings.TrimSpace(config.Command)
	if command == "" {
		command = defaultCommand
	}
	args := config.Args
	if args == nil {
		args = slices.Clone(defaultArgs)
	}
	return domain.Resolved{Backend: factory(command, args), Model: config.Model, Effort: config.Effort}, nil
}
