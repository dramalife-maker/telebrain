//go:build !updatetest

package selfupdate

// DefaultSource is the releases of telebrain on GitHub. Nothing can point a normal build elsewhere.
func DefaultSource() Source { return Source{} }
