package brain

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	settingsdomain "telebrain/domain/settings"
)

// AccessNote is Options.AccessNote for the configured agents: the enabled projects the agent may access and the memory
// file of its home.
func AccessNote(projects ProjectLister, agents map[string]settingsdomain.AgentConfig) func(ctx context.Context, agentName, home string) string {
	return func(ctx context.Context, agentName, home string) string {
		memoryLine := "你的記憶檔是 " + filepath.Join(home, ".brain", "MEMORY.md") + "，可以讀取與更新。"
		listed, err := projects.Handle(ctx)
		if err != nil {
			slog.WarnContext(ctx, "could not list the projects for a new session", "agent", agentName, "error", err)
			return "讀不到你可以存取的專案清單。\n" + memoryLine
		}
		var accessible []int64
		if ids := agents[agentName].Projects; ids != nil {
			accessible = *ids
		}
		var lines []string
		for _, candidate := range listed {
			if !candidate.Enabled || !slices.Contains(accessible, candidate.ID) {
				continue
			}
			access := "唯讀"
			if candidate.Writable {
				access = "可寫"
			}
			line := "- " + candidate.Name + "（" + access + "）" + candidate.Path
			if description := strings.Join(strings.Fields(candidate.Description), " "); description != "" {
				line += "：" + description
			}
			lines = append(lines, line)
		}
		if len(lines) == 0 {
			return "你目前沒有可存取的專案。\n" + memoryLine
		}
		return "你可以存取的專案：\n" + strings.Join(lines, "\n") + "\n" + memoryLine
	}
}
