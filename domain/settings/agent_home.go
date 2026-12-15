package settings

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"telebrain/domain/agenthome"
)

// NormalizeAgentHomes trims every carried home_dir.
func (config *Config) NormalizeAgentHomes() {
	for name, agent := range config.Agents {
		if agent.HomeDir == nil {
			continue
		}
		trimmed := strings.TrimSpace(*agent.HomeDir)
		agent.HomeDir = &trimmed
		config.Agents[name] = agent
	}
}

// MatchAgents maps the name of every agent of next that is a stored one to its stored name: by id, or by name when the
// id is not carried. An agent that is not in the result is new, and a stored agent that is no value of it is removed.
func MatchAgents(stored, next map[string]AgentConfig) map[string]string {
	names := make(map[int64]string, len(stored))
	for name, agent := range stored {
		if agent.ID != nil {
			names[*agent.ID] = name
		}
	}
	matched := make(map[string]string, len(next))
	claimed := make(map[string]bool, len(next))
	ordered := slices.Sorted(maps.Keys(next))
	claim := func(name, storedName string) {
		matched[name], claimed[storedName] = storedName, true
	}
	// carried ids claim their agents before any name does
	for _, name := range ordered {
		if id := next[name].ID; id != nil {
			if storedName, isStored := names[*id]; isStored && !claimed[storedName] {
				claim(name, storedName)
			}
		}
	}
	for _, name := range ordered {
		if _, isStored := stored[name]; isStored && next[name].ID == nil && !claimed[name] {
			claim(name, name)
		}
	}
	return matched
}

// FollowRenamedBrain points a brain.agent and an inbox.analysis_agent that still name a renamed agent at its new name. A
// name of an agent of the configuration, and a blank inbox.analysis_agent, stay.
func (config *Config) FollowRenamedBrain(stored map[string]AgentConfig) {
	config.Brain.Agent = config.followRenamed(stored, config.Brain.Agent)
	if strings.TrimSpace(config.Inbox.AnalysisAgent) != "" {
		config.Inbox.AnalysisAgent = config.followRenamed(stored, config.Inbox.AnalysisAgent)
	}
}

// followRenamed is the new name of the stored agent current names, or current when it names an agent of the
// configuration or no renamed one.
func (config *Config) followRenamed(stored map[string]AgentConfig, current string) string {
	if _, exists := config.Agents[current]; exists {
		return current
	}
	for name, storedName := range MatchAgents(stored, config.Agents) {
		if storedName == current {
			return name
		}
	}
	return current
}

// checkAgentHomes refuses a changed home that is not an absolute path of an existing folder.
func (config Config) checkAgentHomes(stored map[string]AgentConfig) []FieldError {
	var errors []FieldError
	matched := MatchAgents(stored, config.Agents)
	for _, name := range slices.Sorted(maps.Keys(config.Agents)) {
		home := config.Agents[name].HomeDir
		if home == nil {
			continue
		}
		path := strings.TrimSpace(*home)
		former := stored[matched[name]].HomeDir
		if path == "" || (former != nil && *former == path) || isHomeFolder(path) {
			continue
		}
		errors = append(errors, FieldError{Field: "agents." + name + ".home_dir", Message: "agent「" + name + "」的家必須是已存在資料夾的絕對路徑：" + path})
	}
	return errors
}

// isHomeFolder tells whether path can be stored as a home: an existing folder given as a drive or slash path.
func isHomeFolder(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, `\`) && agenthome.IsFolder(path)
}
