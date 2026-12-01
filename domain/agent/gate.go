package agent

import (
	"errors"
	"fmt"
)

// ErrUngatedAgent is an agent whose backend cannot put every tool call through the permission gate, asked to handle
// untrusted content.
var ErrUngatedAgent = errors.New("agent does not enforce the permission gate")

// GateAware is implemented by a Backend that says whether it asks the permission gate before it runs a tool. A Backend
// that does not implement it is not trusted with untrusted content: a new Backend must declare it.
type GateAware interface {
	EnforcesPermissionGate() bool
}

// EveryToolAsker is implemented by a Backend that says whether OpenOptions.AskBeforeEveryTool makes its agent ask the
// permission gate before every tool call. A Backend that does not implement it cannot.
type EveryToolAsker interface {
	AsksBeforeEveryTool() bool
}

// AsksBeforeEveryTool reports whether the backend of the resolved agent declares that it can be told to ask before every
// tool call.
func AsksBeforeEveryTool(resolved Resolved) bool {
	asker, ok := resolved.Backend.(EveryToolAsker)
	return ok && asker.AsksBeforeEveryTool()
}

// RequireGated fails with ErrUngatedAgent unless the backend of the resolved agent declares both that it enforces the
// permission gate and that it can ask before every tool call. A turn whose prompt carries untrusted content (messages
// written by other people) must not start on any other agent.
func RequireGated(name string, resolved Resolved) error {
	if aware, ok := resolved.Backend.(GateAware); ok && aware.EnforcesPermissionGate() && AsksBeforeEveryTool(resolved) {
		return nil
	}
	return fmt.Errorf("agent %q 不能保證每個工具都先經過權限閘門，不可信的收件匣內容只能交給能保證的 agent（目前只有 claude-code）：%w", name, ErrUngatedAgent)
}
