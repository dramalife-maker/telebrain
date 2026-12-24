package settings

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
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
	// ConfigDir is the account folder of a claude-code provider, given to the agent as CLAUDE_CONFIG_DIR; blank is the
	// default Claude login of the machine. It may start with ~ for the home folder.
	ConfigDir string `json:"config_dir"`
}

// MaxProviderNameRunes is the longest name of a provider, in characters.
const MaxProviderNameRunes = 40

// ConfigDirVariable is the environment variable that names the account folder of Claude Code.
const ConfigDirVariable = "CLAUDE_CONFIG_DIR"

// Launch is the process a provider starts.
type Launch struct {
	Command string
	Args    []string
	// Env are the "name=value" entries added to the process environment, sorted by name, then CLAUDE_CONFIG_DIR of a
	// provider with an account folder; nil when there are none.
	Env []string
	// Name is the name of the provider; ConfigDir is its expanded account folder, "" for none.
	Name      string
	ConfigDir string
	// ConfigDirRefused is set when the account folder is not a local absolute path; ConfigDir then holds it as given and
	// the process must not start.
	ConfigDirRefused bool
}

// ExpandConfigDir is an account folder with a leading ~ replaced by the home folder and cleaned; ok is false unless
// the cleaned result is a local absolute path. On Windows that is a path that starts with a drive letter and a colon; a
// network path (UNC, also written with forward slashes) or a device path is refused, so no program is started in or reads
// a file from a share.
func ExpandConfigDir(dir string) (expanded string, ok bool) {
	dir = strings.TrimSpace(dir)
	if dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return dir, false
		}
		dir = filepath.Join(home, dir[1:])
	}
	if dir == "" || !filepath.IsAbs(dir) {
		return dir, false
	}
	dir = filepath.Clean(dir)
	return dir, isLocalPath(dir)
}

// isLocalPath is whether the cleaned absolute path is on a local disk.
func isLocalPath(path string) bool {
	if runtime.GOOS != "windows" {
		return true
	}
	volume := filepath.VolumeName(path)
	letter := len(volume) == 2 && (volume[0] >= 'A' && volume[0] <= 'Z' || volume[0] >= 'a' && volume[0] <= 'z')
	if !letter || volume[1] != ':' {
		return false
	}
	return len(path) > 2 && (path[2] == '\\' || path[2] == '/')
}

// configDirKey is what two account folders are compared by: expanded and cleaned, without case on Windows.
func configDirKey(dir string) string {
	expanded, _ := ExpandConfigDir(dir)
	if runtime.GOOS == "windows" {
		return strings.ToLower(expanded)
	}
	return expanded
}

// ChangedConfigDirs is the ids of the stored providers whose account folder differs in after; a provider that is not in
// before is not counted.
func ChangedConfigDirs(before, after []ProviderConfig) map[int64]bool {
	stored := make(map[int64]string, len(before))
	for _, provider := range before {
		stored[provider.ID] = configDirKey(provider.ConfigDir)
	}
	changed := map[int64]bool{}
	for _, provider := range after {
		if key, found := stored[provider.ID]; found && key != configDirKey(provider.ConfigDir) {
			changed[provider.ID] = true
		}
	}
	return changed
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
	launch.Name = provider.Name
	if dir := strings.TrimSpace(provider.ConfigDir); dir != "" && provider.Kind == ProfileClaudeCode {
		expanded, ok := ExpandConfigDir(dir)
		launch.ConfigDir, launch.ConfigDirRefused = expanded, !ok
		if ok {
			launch.Env = append(launch.Env, ConfigDirVariable+"="+launch.ConfigDir)
		}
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
	ids, names, folders := map[int64]bool{}, map[string]bool{}, map[string]string{}
	for _, provider := range config.Providers {
		name := strings.TrimSpace(provider.Name)
		nameKey := strings.ToLower(name)
		message := ""
		switch {
		case provider.ID <= 0:
			message = fmt.Sprintf("AI Provider %q 的 id 必須是正整數", name)
		case ids[provider.ID]:
			message = fmt.Sprintf("AI Provider 的 id %d 重複", provider.ID)
		case name == "":
			message = fmt.Sprintf("AI Provider（id %d）的名稱不得空白", provider.ID)
		case utf8.RuneCountInString(name) > MaxProviderNameRunes:
			message = fmt.Sprintf("AI Provider（id %d）的名稱不得超過 %d 個字", provider.ID, MaxProviderNameRunes)
		case names[nameKey]:
			message = fmt.Sprintf("AI Provider 的名稱 %q 重複（不分大小寫）", name)
		case !slices.ContainsFunc(DefaultProviders(), func(known ProviderConfig) bool { return known.Kind == provider.Kind }):
			message = fmt.Sprintf("AI Provider %q 的 kind %q 不支援", name, provider.Kind)
		default:
			message = provider.Env.problem(name)
			if message == "" {
				message = provider.configDirProblem(name, folders)
			}
		}
		ids[provider.ID], names[nameKey] = true, true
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

// configDirProblem describes what is wrong with the account folder of the provider or with a variable that would set it,
// or returns ""; folders are the folders of the providers checked before, by comparison key, with their names.
func (provider ProviderConfig) configDirProblem(name string, folders map[string]string) string {
	for variable := range provider.Env {
		if strings.EqualFold(variable, ConfigDirVariable) {
			return fmt.Sprintf("AI Provider %q 的環境變數不能設 %s，請改填「帳號資料夾」", name, ConfigDirVariable)
		}
	}
	dir := strings.TrimSpace(provider.ConfigDir)
	if dir == "" {
		return ""
	}
	if provider.Kind != ProfileClaudeCode {
		return fmt.Sprintf("AI Provider %q 的類型是 %s，只有 claude-code 可以指定帳號資料夾", name, provider.Kind)
	}
	if _, ok := ExpandConfigDir(dir); !ok {
		return fmt.Sprintf("AI Provider %q 的帳號資料夾必須是本機磁碟的絕對路徑（可用 ~ 代表家目錄，不能是網路路徑）", name)
	}
	key := configDirKey(dir)
	if other, taken := folders[key]; taken {
		return fmt.Sprintf("AI Provider %q 與 %q 的帳號資料夾重複", name, other)
	}
	folders[key] = name
	return ""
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
