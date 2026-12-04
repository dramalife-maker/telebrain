package brain

import (
	"path/filepath"
	"slices"
	"strings"

	domain "telebrain/domain/agent"
	"telebrain/domain/project"
)

// configurationFiles are the files of a home that make the CLI of an agent run commands or load MCP servers.
var configurationFiles = []string{
	filepath.Join(".claude", "settings.json"),
	filepath.Join(".claude", "settings.local.json"),
	".mcp.json",
}

// configurationFolder holds configuration files; a removal or a move that names it changes them.
const configurationFolder = ".claude"

// ChangesConfiguration tells whether ask edits, removes or moves a configuration file of the home: every way of writing
// its path counts, links followed and letter case ignored, and a removal or a move of the folder that holds such files.
// A shell command names no file and is not seen.
func (gate *HomeGate) ChangesConfiguration(ask domain.PermissionAsk) bool {
	if !ChangesFiles(ask) {
		return false
	}
	var protected []string
	for _, name := range configurationFiles {
		protected = append(protected, gate.spellings(name)...)
	}
	if !isEdit(ask) {
		protected = append(protected, gate.spellings(configurationFolder)...)
	}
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
			if slices.ContainsFunc(protected, func(file string) bool { return strings.EqualFold(file, target) }) {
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
