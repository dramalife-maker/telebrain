package brain

import (
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/project"
)

// configurationFolders are the folders, at any depth of a home, the CLI of an agent takes settings, hooks, subagents and
// skills from (names in lower case); mcpFile names the MCP servers it loads from the home.
var configurationFolders = []string{".claude", ".agents", ".cursor"}

const mcpFile = ".mcp.json"

// ChangesConfiguration tells whether ask edits, removes or moves the configuration of the CLI in the home: a .claude,
// .agents or .cursor folder at any depth with everything in it, and the .mcp.json of the home. Every way of writing a
// path counts, links followed and letter case ignored. A shell command names no file and is not seen, nor is a file
// outside these that a link inside them leads to. The target of a linked folder written by its own path is known only
// for a folder at the top of the home.
func (gate *HomeGate) ChangesConfiguration(ask domain.PermissionAsk) bool {
	if !ChangesFiles(ask) {
		return false
	}
	homes := gate.spellings("")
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
			isBelow := func(home string) bool { return isInConfigurationFolder(home, target) }
			if slices.ContainsFunc(files, isFile) || slices.ContainsFunc(folders, isUnder) || slices.ContainsFunc(homes, isBelow) {
				return true
			}
		}
	}
	return false
}

// isInConfigurationFolder tells whether path is below home and a part of it under home is a configuration folder.
func isInConfigurationFolder(home, path string) bool {
	relative, err := filepath.Rel(strings.ToLower(home), strings.ToLower(path))
	if err != nil || !filepath.IsLocal(relative) {
		return false
	}
	return slices.ContainsFunc(strings.Split(relative, string(filepath.Separator)), func(part string) bool {
		return slices.Contains(configurationFolders, part)
	})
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
