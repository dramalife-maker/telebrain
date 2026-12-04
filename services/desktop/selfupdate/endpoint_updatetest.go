//go:build updatetest

// This file is in test builds only (go build -tags updatetest), for trying a download and a restart against a fake
// GitHub on this machine.

package selfupdate

import (
	"os"
	"strings"
)

// envTestAPI names the base URL of the fake GitHub API; only a loopback one is taken.
const envTestAPI = "TELEBRAIN_UPDATE_TEST_API"

// DefaultSource is the fake releases API of TELEBRAIN_UPDATE_TEST_API, or the releases of telebrain on GitHub.
func DefaultSource() Source {
	if base := os.Getenv(envTestAPI); strings.HasPrefix(base, "http://127.0.0.1:") {
		return Source{BaseURL: base}
	}
	return Source{}
}
