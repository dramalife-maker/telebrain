// Package permission decides what an agent may do in a project: the rules of the project writable flag.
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

// Allows reports whether a project with the given writable flag lets the action run: on a read-only project a
// write is refused, reads and commands run; a writable project allows everything.
func Allows(action Action, writable bool) bool {
	return writable || action != Write
}
