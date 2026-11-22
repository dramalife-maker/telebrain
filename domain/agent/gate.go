package agent

import (
	"errors"
	"fmt"
)

// ErrUngatedAgent is an agent whose backend does not stop at the permission gate, asked to handle untrusted content.
var ErrUngatedAgent = errors.New("agent does not enforce the permission gate")

// GateAware is implemented by a Backend that can say whether it asks the permission gate before it runs a tool. A
// Backend that does not implement it counts as gated.
type GateAware interface {
	EnforcesPermissionGate() bool
}

// RequireGated fails with ErrUngatedAgent when the backend of the resolved agent bypasses the permission gate. A turn whose
// prompt carries untrusted content (messages written by other people) must not start on such an agent.
func RequireGated(name string, resolved Resolved) error {
	if aware, ok := resolved.Backend.(GateAware); ok && !aware.EnforcesPermissionGate() {
		return fmt.Errorf("agent %q 不經過權限閘門（一律 bypass），不可信的收件匣內容需要尊重權限閘門的 agent：%w", name, ErrUngatedAgent)
	}
	return nil
}
