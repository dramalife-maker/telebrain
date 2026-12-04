package acp

import (
	"encoding/json"
	"strings"
)

// toolAccess is what a permission request says about the files and the command of the tool.
type toolAccess struct {
	// paths are the file paths of the locations and of the file_path, path, Path and notebook_path inputs, without repeats.
	paths []string
	// unsafe is true when a path field is malformed or a glob or file name pattern can leave the path it is given.
	unsafe bool
	// malformed is true when the locations, the raw input or a path field could not be read.
	malformed bool
	command   string
	// glob is the file name filter of a search.
	glob string
	// asksUser is true when the raw input holds questions with their options, the input of AskUserQuestion.
	asksUser bool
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
			access.unsafe, access.malformed = true, true
		}
		for _, entry := range entries {
			path, isText := text(entry["path"])
			if !isText {
				access.unsafe, access.malformed = true, true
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
		access.unsafe, access.malformed = true, true
		return access
	}
	for _, key := range []string{"file_path", "path", "Path", "notebook_path"} {
		if value, found := input[key]; found && present(value) {
			path, isText := text(value)
			if !isText {
				access.unsafe, access.malformed = true, true
				continue
			}
			add(path)
		}
	}
	access.asksUser = holdsQuestions(input["questions"])
	for key, value := range input {
		if !knownField(key) && holdsPath(value) {
			access.unsafe = true
		}
	}
	var patterns []string
	if glob, isText := text(input["glob"]); isText {
		access.glob = glob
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

// mcpServerOf is the MCP server claude-agent-acp names in the _meta of a tool call; blank when there is none.
func mcpServerOf(meta json.RawMessage) string {
	var decoded struct {
		ClaudeCode struct {
			MCPServer struct {
				Name string `json:"name"`
			} `json:"mcpServer"`
		} `json:"claudeCode"`
	}
	if json.Unmarshal(meta, &decoded) != nil {
		return ""
	}
	return decoded.ClaudeCode.MCPServer.Name
}

// holdsQuestions reports whether a JSON value is a non-empty list of questions, each with its text and options.
func holdsQuestions(raw json.RawMessage) bool {
	var questions []struct {
		Question string            `json:"question"`
		Options  []json.RawMessage `json:"options"`
	}
	if json.Unmarshal(raw, &questions) != nil || len(questions) == 0 {
		return false
	}
	for _, question := range questions {
		if question.Question == "" || question.Options == nil {
			return false
		}
	}
	return true
}

// knownField reports whether a field of the raw input has its own reading above: the path fields, the patterns and the
// command.
func knownField(key string) bool {
	switch key {
	case "file_path", "path", "Path", "notebook_path", "glob", "pattern", "output_mode", "command", "CommandLine":
		return true
	}
	return false
}

// holdsPath reports whether a JSON value is, or holds, a text that looks like a path.
func holdsPath(raw json.RawMessage) bool {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return false
	}
	return valueHoldsPath(value)
}

func valueHoldsPath(value any) bool {
	switch typed := value.(type) {
	case string:
		return looksLikePath(typed)
	case []any:
		for _, item := range typed {
			if valueHoldsPath(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range typed {
			if valueHoldsPath(item) {
				return true
			}
		}
	}
	return false
}

// looksLikePath reports whether text names a place in the file system: it has a path separator, starts at the home
// directory or climbs with .., or starts with a drive letter.
func looksLikePath(text string) bool {
	hasDrive := len(text) >= 2 && text[1] == ':' && (text[0]|0x20 >= 'a' && text[0]|0x20 <= 'z')
	return strings.ContainsAny(text, `/\`) || strings.HasPrefix(text, "~") || text == ".." || hasDrive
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
