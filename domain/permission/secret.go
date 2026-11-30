package permission

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	// secretNames match the names, in lower case, of the secret files: databases, login sessions and environment files.
	secretNames = []string{
		"*.db", "*.db-wal", "*.db-shm", "*.db.bak-*", "*.brain-replied",
		"*.session", "*.session.tmp", "telegram_user*.session*",
		".env", ".env.*",
	}
	// secretFolders are the folder names under which every file is secret.
	secretFolders = []string{"logs", "webview"}
	// plainFilter is a search filter that is one pattern of a file name.
	plainFilter = regexp.MustCompile(`^[A-Za-z0-9_.*?-]+$`)
)

// IsSecretFile reports whether a path names a file that a turn with untrusted content must not read, in any letter
// case. Only the text of the path counts, so a path that may go through a link must be checked with its links resolved
// too. A part with a colon after the drive names a data stream and counts as secret.
func IsSecretFile(path string) bool {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) > 0 && len(parts[0]) == 2 && parts[0][1] == ':' {
		parts = parts[1:]
	}
	for index, part := range parts {
		if strings.Contains(part, ":") {
			return true
		}
		// Windows opens a name with trailing dots and spaces as the name without them
		name := strings.ToLower(strings.TrimRight(part, ". "))
		if slices.Contains(secretFolders, name) {
			return true
		}
		if index == len(parts)-1 && slices.ContainsFunc(secretNames, func(pattern string) bool {
			matched, _ := filepath.Match(pattern, name)
			return matched
		}) {
			return true
		}
	}
	return false
}

// FilterMayMatch reports whether a search narrowed by filter can reach a file called name. Only one pattern of a file
// name narrows a search; with any other filter, or none, the answer is yes.
func FilterMayMatch(filter, name string) bool {
	if !plainFilter.MatchString(filter) {
		return true
	}
	matched, err := filepath.Match(strings.ToLower(filter), strings.ToLower(name))
	return matched || err != nil
}
