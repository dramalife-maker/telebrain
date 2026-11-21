package harness

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
)

// AuditDeniedMarker is the prefix telebrain writes into audit_log on a denied permission.
const AuditDeniedMarker = "[大腦越權被拒]"

// AuditLogContains reports whether the instance database (including WAL) holds substring.
// Used to observe audit_log rows without an HTTP API.
func (instance *Instance) AuditLogContains(substring string) bool {
	needle := []byte(substring)
	for _, path := range []string{instance.DBPath, instance.DBPath + "-wal", instance.DBPath + "-shm"} {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if bytes.Contains(data, needle) {
			return true
		}
	}
	return false
}

// WaitAuditLog waits until AuditLogContains(substring) is true.
func (instance *Instance) WaitAuditLog(t testing.TB, substring string, timeout time.Duration) {
	t.Helper()
	Eventually(t, timeout, "audit log containing "+substring, func() bool {
		return instance.AuditLogContains(substring)
	})
}

// AuditDeniedFor reports whether an audit entry for kind and title was recorded.
func (instance *Instance) AuditDeniedFor(kind, title string) bool {
	return instance.AuditLogContains(AuditDeniedMarker) &&
		instance.AuditLogContains(kind) &&
		(title == "" || instance.AuditLogContains(title) || instance.AuditLogContains(strings.TrimSpace(title)))
}
