package brain

import (
	"fmt"
	"os"

	"telebrain/domain/agenthome"
	settingsdomain "telebrain/domain/settings"
)

// AgentHomes is Options.Home for the configured agents. The default home is created when it is missing; a configured
// one that is not a folder is an error.
func AgentHomes(homes agenthome.Homes, agents map[string]settingsdomain.AgentConfig) func(string) (string, error) {
	return func(name string) (string, error) {
		agent, isConfigured := agents[name]
		if !isConfigured || agent.ID == nil {
			return "", fmt.Errorf("agent %q 不在設定裡，找不到它的家", name)
		}
		configured := ""
		if agent.HomeDir != nil {
			configured = *agent.HomeDir
		}
		home := homes.Of(*agent.ID, configured)
		if configured == "" {
			if err := os.MkdirAll(home, 0o750); err != nil {
				return "", fmt.Errorf("建立 agent %q 的家失敗：%w", name, err)
			}
		} else if !agenthome.IsFolder(home) {
			return "", fmt.Errorf("agent %q 的家不是資料夾：%s", name, home)
		}
		return home, nil
	}
}
