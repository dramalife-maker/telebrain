package agent

import (
	"errors"
	"fmt"
)

// ErrUngatedAgent is an agent whose backend does not stop at the permission gate, asked to handle untrusted content.
var ErrUngatedAgent = errors.New("agent does not enforce the permission gate")

// GateAware is implemented by a Backend that says whether it asks the permission gate before it runs a tool. A Backend
// that does not implement it is not trusted with untrusted content: a new Backend must declare it.
type GateAware interface {
	EnforcesPermissionGate() bool
}

// RequireGated fails with ErrUngatedAgent unless the backend of the resolved agent declares that it enforces the
// permission gate. A turn whose prompt carries untrusted content (messages written by other people) must not start on
// any other agent.
func RequireGated(name string, resolved Resolved) error {
	if aware, ok := resolved.Backend.(GateAware); ok && aware.EnforcesPermissionGate() {
		return nil
	}
	return fmt.Errorf("agent %q 沒有宣告尊重權限閘門（或一律 bypass），不可信的收件匣內容需要明確尊重權限閘門的 agent：%w", name, ErrUngatedAgent)
}
