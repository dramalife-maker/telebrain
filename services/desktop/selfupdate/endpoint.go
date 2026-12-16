//go:build !updatetest

package selfupdate

// DefaultSource is the releases of telebrain on GitHub, signed with the release key. Nothing can point a normal build
// elsewhere.
func DefaultSource() Source { return Source{PublicKey: releaseKey} }
