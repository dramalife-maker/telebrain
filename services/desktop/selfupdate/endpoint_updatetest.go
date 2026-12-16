//go:build updatetest

// This file is in test builds only (go build -tags updatetest), for trying a download and a restart against a fake
// GitHub on this machine.

package selfupdate

import (
	"crypto/ed25519"
	"os"
	"strings"
)

const (
	// envTestAPI names the base URL of the fake GitHub API; only a loopback one is taken.
	envTestAPI = "TELEBRAIN_UPDATE_TEST_API"
	// envTestKey holds the base64 public key whose signature a test build wants instead of the release key, while
	// envTestAPI is a loopback address.
	envTestKey = "TELEBRAIN_UPDATE_TEST_KEY"
)

// testAPI is the base URL of the fake GitHub API when it is a loopback one.
func testAPI() (string, bool) {
	base := os.Getenv(envTestAPI)
	return base, strings.HasPrefix(base, "http://127.0.0.1:")
}

// PinnedKey is the public key the signatures of a release are checked against: envTestKey while envTestAPI is a
// loopback address, else the release key. A malformed envTestKey is an error.
func PinnedKey() (ed25519.PublicKey, error) {
	if _, loopback := testAPI(); loopback {
		if text := os.Getenv(envTestKey); text != "" {
			return ParsePublicKey(text)
		}
	}
	return ReleaseKey()
}

// DefaultSource is the fake releases API of envTestAPI, or the releases of telebrain on GitHub, signed with PinnedKey.
// A key that cannot be read refuses the source.
func DefaultSource() Source {
	key, err := PinnedKey()
	source := Source{PublicKey: key, Err: err}
	if base, loopback := testAPI(); loopback {
		source.BaseURL = base
	}
	return source
}
