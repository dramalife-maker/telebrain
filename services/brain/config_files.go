package brain

import (
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/project"
)

// configurationFolders are the folders of a home the CLI of an agent takes settings, hooks, subagents and skills from;
// mcpFile names the MCP servers it loads.
var configurationFolders = []string{".claude", ".agents"}

const mcpFile = ".mcp.json"

// ChangesConfiguration tells whether ask edits, removes or moves the configuration of the CLI in the home: the .claude
// and .agents folders with everything in them, and .mcp.json. Every way of writing a path counts, links followed and
// letter case ignored. A shell command names no file and is not seen, nor is a file outside these that a link inside
// them leads to.
func (gate *HomeGate) ChangesConfiguration(ask domain.PermissionAsk) bool {
	if !ChangesFiles(ask) {
		return false
	}
	var folders []string
	for _, name := range configurationFolders {
		folders = append(folders, gate.spellings(name)...)
	}
	files := gate.spellings(mcpFile)
	for _, path := range ask.Paths {
		if !filepath.IsAbs(path) {
			path = gate.home + string(filepath.Separator) + path
		}
		path = asOpened(path)
		targets := []string{filepath.Clean(path)}
		if real, ok := project.RealPath(path); ok {
			targets = append(targets, asOpened(real))
		}
		for _, target := range targets {
			isFile := func(file string) bool { return strings.EqualFold(file, target) }
			isUnder := func(folder string) bool { return isInside(strings.ToLower(folder), strings.ToLower(target)) }
			if slices.ContainsFunc(files, isFile) || slices.ContainsFunc(folders, isUnder) {
				return true
			}
		}
	}
	return false
}

// spellings are the path of name in the home and, when it differs, the path it leads to.
func (gate *HomeGate) spellings(name string) []string {
	path := filepath.Join(gate.home, name)
	result := []string{path}
	if real, ok := project.RealPath(path); ok && real != path {
		result = append(result, asOpened(real))
	}
	return result
}

// asOpened is path as Windows opens it: without the name of a data stream and without the dots and spaces that end a
// part.
func asOpened(path string) string {
	volume := filepath.VolumeName(path)
	parts := strings.FieldsFunc(path[len(volume):], func(r rune) bool { return r == '/' || r == '\\' })
	for index, part := range parts {
		if part == "." || part == ".." {
			continue
		}
		name, _, _ := strings.Cut(part, ":")
		parts[index] = strings.TrimRight(name, ". ")
	}
	return filepath.Clean(volume + string(filepath.Separator) + strings.Join(parts, string(filepath.Separator)))
}
