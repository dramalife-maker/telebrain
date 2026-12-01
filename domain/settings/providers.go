package settings

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// EnvVars are the environment variables of a provider by name; every value is a secret.
type EnvVars map[string]string

// ProviderConfig is one AI Provider: how a tool is launched. A blank Command and nil Args mean the defaults of Kind.
type ProviderConfig struct {
	ID      int64       `json:"id"`
	Kind    ProfileName `json:"kind"`
	Name    string      `json:"name"`
	Command string      `json:"command"`
	Args    []string    `json:"args"`
	Env     EnvVars     `json:"env"`
}

// Launch is the process a provider starts.
type Launch struct {
	Command string
	Args    []string
	// Env are the "name=value" entries added to the process environment, sorted by name; nil when there are none.
	Env []string
}

// defaultProviderKinds are the default providers in the order of their ids, with the ids the database seeds and their
// display names. Id 4 is not used.
var defaultProviderKinds = []struct {
	id   int64
	kind ProfileName
	name string
}{
	{1, ProfileClaudeCode, "Claude Code"},
	{2, ProfileCursor, "Cursor"},
	{3, ProfileAgy, "Antigravity"},
	{5, ProfileCodex, "Codex"},
}

// DefaultProviders are the providers every database starts with, one per kind, with the ids the database seeds.
func DefaultProviders() []ProviderConfig {
	providers := make([]ProviderConfig, 0, len(defaultProviderKinds))
	for _, entry := range defaultProviderKinds {
		providers = append(providers, ProviderConfig{ID: entry.id, Kind: entry.kind, Name: entry.name, Env: EnvVars{}})
	}
	return providers
}

// Launch is the effective process of the provider.
func (provider ProviderConfig) Launch() Launch {
	defaultCommand, defaultArgs := ProfileDefaults(provider.Kind)
	launch := Launch{Command: strings.TrimSpace(provider.Command), Args: slices.Clone(provider.Args)}
	if launch.Command == "" {
		launch.Command = defaultCommand
	}
	if launch.Args == nil {
		launch.Args = defaultArgs
	}
	for _, name := range slices.Sorted(maps.Keys(provider.Env)) {
		launch.Env = append(launch.Env, name+"="+provider.Env[name])
	}
	return launch
}

// Provider returns the provider with the id.
func (config Config) Provider(id int64) (ProviderConfig, bool) {
	for _, provider := range config.Providers {
		if provider.ID == id {
			return provider, true
		}
	}
	return ProviderConfig{}, false
}

// DefaultProvider returns the default provider of a kind: the one with the smallest id.
func (config Config) DefaultProvider(kind ProfileName) (ProviderConfig, bool) {
	var found ProviderConfig
	isFound := false
	for _, provider := range config.Providers {
		if provider.Kind == kind && (!isFound || provider.ID < found.ID) {
			found, isFound = provider, true
		}
	}
	return found, isFound
}

// AgentKind returns the kind of the provider an agent references, or "" when the agent or its provider is unknown.
func (config Config) AgentKind(name string) ProfileName {
	agent, isConfigured := config.Agents[name]
	if !isConfigured {
		return ""
	}
	provider, _ := config.Provider(agent.ProviderID)
	return provider.Kind
}

// checkProviders reports the first problem of every provider and every agent that references no provider. A message
// never carries the value of an environment variable.
func (config Config) checkProviders() []FieldError {
	var errors []FieldError
	ids, names := map[int64]bool{}, map[string]bool{}
	for _, provider := range config.Providers {
		name := strings.TrimSpace(provider.Name)
		message := ""
		switch {
		case provider.ID <= 0:
			message = fmt.Sprintf("AI Provider %q 的 id 必須是正整數", name)
		case ids[provider.ID]:
			message = fmt.Sprintf("AI Provider 的 id %d 重複", provider.ID)
		case name == "":
			message = fmt.Sprintf("AI Provider（id %d）的名稱不得空白", provider.ID)
		case names[name]:
			message = fmt.Sprintf("AI Provider 的名稱 %q 重複", name)
		case !slices.ContainsFunc(DefaultProviders(), func(known ProviderConfig) bool { return known.Kind == provider.Kind }):
			message = fmt.Sprintf("AI Provider %q 的 kind %q 不支援", name, provider.Kind)
		default:
			message = provider.Env.problem(name)
		}
		ids[provider.ID], names[name] = true, true
		if message != "" {
			errors = append(errors, FieldError{Field: "providers", Message: message})
		}
	}
	for _, agentName := range slices.Sorted(maps.Keys(config.Agents)) {
		if id := config.Agents[agentName].ProviderID; !ids[id] {
			errors = append(errors, FieldError{Field: "agents", Message: fmt.Sprintf("agent %q 指到不存在的 AI Provider（id %d）", agentName, id)})
		}
	}
	return errors
}

// problem describes the first variable of the provider that cannot be given to a process, or returns "". Names are
// compared without case, because Windows reads them that way.
func (env EnvVars) problem(provider string) string {
	seen := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(env)) {
		folded := strings.ToUpper(name)
		switch {
		case name == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "=\x00"):
			return fmt.Sprintf("AI Provider %q 的環境變數名稱 %q 不合法（不得空白、前後有空格或含「=」）", provider, name)
		case seen[folded]:
			return fmt.Sprintf("AI Provider %q 有兩個只差大小寫的環境變數 %q", provider, name)
		case strings.ContainsRune(env[name], 0):
			return fmt.Sprintf("AI Provider %q 的環境變數 %q 的值含無法使用的字元", provider, name)
		case env[name] == SecretMask:
			return fmt.Sprintf("AI Provider %q 的環境變數 %q：%s 為遮罩保留值，請填入實際內容", provider, name, SecretMask)
		}
		seen[folded] = true
	}
	return ""
}

// masked returns the variables with every value replaced by SecretMask.
func (env EnvVars) masked() EnvVars {
	hidden := make(EnvVars, len(env))
	for name := range env {
		hidden[name] = SecretMask
	}
	return hidden
}
