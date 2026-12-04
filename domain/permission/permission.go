// Package permission tells what a tool request of an agent does.
package permission

import "strings"

// Action is what a tool request does.
type Action int

// Actions.
const (
	// Read looks at files or the web and changes nothing.
	Read Action = iota + 1
	// Write changes or removes files; a request of an unknown kind is a write.
	Write
	// Execute runs a command.
	Execute
)

// ActionOf maps the tool kind an agent reports, in any letter case, to its action.
func ActionOf(kind string) Action {
	switch strings.ToLower(kind) {
	case "read", "search", "fetch", "think":
		return Read
	case "execute":
		return Execute
	default:
		return Write
	}
}
