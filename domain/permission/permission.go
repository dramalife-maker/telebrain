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

// Trigger is what started the session the request comes from.
type Trigger int

// Triggers.
const (
	// Chat is a person talking to the brain, who can be asked.
	Chat Trigger = iota + 1
	// Schedule is the scheduler firing with nobody online to ask.
	Schedule
)

// Permits reports whether a project with the given writable flag lets the action run for the trigger: reads always
// run and a writable project allows everything; on a read-only project a write is refused, and a command runs only
// for a chat, never for a schedule.
func Permits(trigger Trigger, action Action, writable bool) bool {
	switch {
	case action == Read, writable:
		return true
	case action == Write:
		return false
	default:
		return trigger == Chat
	}
}

// Allows is Permits for a chat.
func Allows(action Action, writable bool) bool { return Permits(Chat, action, writable) }
