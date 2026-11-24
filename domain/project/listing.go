package project

import (
	"fmt"
	"strings"
)

// Listing is the text of /project list: one line per project, or a sentence when there is none. A line is the name
// padded to 16 characters, the mode, a [停用] mark for a disabled project, the path and the description in
// parentheses when it has one.
func Listing(projects []Project) string {
	if len(projects) == 0 {
		return "還沒有註冊任何專案。"
	}
	lines := make([]string, 0, len(projects))
	for _, listed := range projects {
		mode := "唯讀"
		if listed.Writable {
			mode = "可寫"
		}
		disabled := ""
		if !listed.Enabled {
			disabled = " [停用]"
		}
		description := ""
		if listed.Description != "" {
			description = "  (" + listed.Description + ")"
		}
		lines = append(lines, fmt.Sprintf("%-16s %s%s  %s%s", listed.Name, mode, disabled, listed.Path, description))
	}
	return strings.Join(lines, "\n")
}
