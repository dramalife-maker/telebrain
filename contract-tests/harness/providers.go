package harness

import "slices"

// UseAgent makes the default provider of kind (the one with the smallest id) run agent, adding one when config has
// none, and returns its id.
func UseAgent(config map[string]any, kind string, agent *FakeAgent) int {
	var found map[string]any
	for _, entry := range providersOf(config) {
		provider, _ := entry.(map[string]any)
		if provider["kind"] == kind && (found == nil || providerID(provider) < providerID(found)) {
			found = provider
		}
	}
	if found == nil {
		return AddProvider(config, kind, kind, agent)
	}
	found["command"], found["args"] = agent.Command, agent.Args()
	return providerID(found)
}

// AddProvider adds a provider of kind that runs agent, with an id no provider of config has, and returns the id.
func AddProvider(config map[string]any, kind, name string, agent *FakeAgent) int {
	providers := providersOf(config)
	id := 1
	for _, entry := range providers {
		if provider, isObject := entry.(map[string]any); isObject {
			id = max(id, providerID(provider)+1)
		}
	}
	config["providers"] = append(slices.Clone(providers), map[string]any{
		"id": id, "kind": kind, "name": name, "command": agent.Command, "args": agent.Args(), "env": map[string]any{},
	})
	return id
}

func providersOf(config map[string]any) []any {
	providers, _ := config["providers"].([]any)
	return providers
}

// providerID reads the id of a provider that was decoded from JSON or built here.
func providerID(provider map[string]any) int {
	switch id := provider["id"].(type) {
	case float64:
		return int(id)
	case int:
		return id
	}
	return 0
}
