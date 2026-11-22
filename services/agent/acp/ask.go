package acp

import (
	"encoding/json"
	"strings"
)

// toolAccess is what a permission request says about the files and the command of the tool.
type toolAccess struct {
	// paths are the file paths of the locations and of the file_path, path and Path inputs, without repeats.
	paths []string
	// unsafe is true when a path field is malformed or a glob or file name pattern can leave the path it is given.
	unsafe  bool
	command string
}

// accessOf reads the locations and the raw input of a tool call; either may be absent.
func accessOf(locations, rawInput json.RawMessage) toolAccess {
	var access toolAccess
	add := func(path string) {
		for _, known := range access.paths {
			if known == path {
				return
			}
		}
		access.paths = append(access.paths, path)
	}
	if present(locations) {
		var entries []map[string]json.RawMessage
		if err := json.Unmarshal(locations, &entries); err != nil {
			access.unsafe = true
		}
		for _, entry := range entries {
			path, isText := text(entry["path"])
			if !isText {
				access.unsafe = true
				continue
			}
			add(path)
		}
	}
	if !present(rawInput) {
		return access
	}
	var input map[string]json.RawMessage
	if err := json.Unmarshal(rawInput, &input); err != nil {
		access.unsafe = true
		return access
	}
	for _, key := range []string{"file_path", "path", "Path"} {
		if value, found := input[key]; found && present(value) {
			path, isText := text(value)
			if !isText {
				access.unsafe = true
				continue
			}
			add(path)
		}
	}
	var patterns []string
	if glob, isText := text(input["glob"]); isText {
		patterns = append(patterns, glob)
	}
	if _, hasMode := input["output_mode"]; !hasMode {
		if pattern, isText := text(input["pattern"]); isText {
			patterns = append(patterns, pattern)
		}
	}
	for _, pattern := range patterns {
		if globEscapes(pattern) {
			access.unsafe = true
		}
	}
	for _, key := range []string{"command", "CommandLine"} {
		if command, isText := text(input[key]); isText {
			access.command = command
			break
		}
	}
	return access
}

func present(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null"
}

func text(raw json.RawMessage) (string, bool) {
	var value string
	if !present(raw) || json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}

// globEscapes reports whether a pattern starts at a root or a drive, climbs with .., or uses braces.
func globEscapes(pattern string) bool {
	hasDrive := len(pattern) >= 2 && pattern[1] == ':' && (pattern[0]|0x20 >= 'a' && pattern[0]|0x20 <= 'z')
	return strings.HasPrefix(pattern, "/") || strings.HasPrefix(pattern, `\`) || hasDrive ||
		strings.Contains(pattern, "..") || strings.ContainsAny(pattern, "{}")
}
