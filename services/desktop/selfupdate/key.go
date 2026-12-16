//go:build !updatetest

package selfupdate

import "crypto/ed25519"

// PinnedKey is the public key the signatures of a release are checked against: the release key. Nothing can change it
// in a normal build.
func PinnedKey() (ed25519.PublicKey, error) { return ReleaseKey() }
