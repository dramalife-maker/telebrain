package query

import (
	"strings"

	settingsdomain "telebrain/domain/settings"
)

// HelloText is the startup greeting for the home conversation: the salutation (omitted when blank), the AI Provider the
// agent of info references and the agent and model of info. An agent that is not in the settings, or whose provider is
// not, is named by the agent alone; a blank model is omitted.
func HelloText(config settingsdomain.Config, info Info) string {
	opening := "👋 我回來了。"
	if config.Brain.OperatorSalutation != nil {
		if salutation := strings.TrimSpace(*config.Brain.OperatorSalutation); salutation != "" {
			opening = "👋 " + salutation + "，我回來了。"
		}
	}
	label := config.Brain.AssistantName() + "："
	model := ""
	if info.Model != nil {
		model = strings.TrimSpace(*info.Model)
	}
	provider, hasProvider := providerOf(config, info.Agent)
	if !hasProvider {
		if model == "" {
			return opening + label + info.Agent
		}
		return opening + label + info.Agent + "（模型：" + model + "）"
	}
	detail := "agent：" + info.Agent
	if model != "" {
		detail += "，模型：" + model
	}
	return opening + label + provider + "（" + detail + "）"
}

// providerOf is the name of the provider the settings give agent.
func providerOf(config settingsdomain.Config, agent string) (string, bool) {
	configured, isConfigured := config.Agents[agent]
	if !isConfigured {
		return "", false
	}
	provider, found := config.Provider(configured.ProviderID)
	return provider.Name, found
}
