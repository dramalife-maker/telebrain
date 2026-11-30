package brain

import (
	"io/fs"
	"path/filepath"
	"slices"

	domain "telebrain/domain/agent"
	"telebrain/domain/permission"
)

// maxSearchedEntries bounds how much of a searched folder is looked through; a larger folder counts as holding a
// secret file. Only tests change it.
var maxSearchedEntries = 100_000

// reachesSecret reports whether a read or a search may reach a secret file: a path it names is one, or a folder it
// searches holds one that its filter does not rule out. A target that cannot be told counts as reaching one. A search
// that names no path searches searchRoot, when there is one.
func reachesSecret(ask domain.PermissionAsk, searchRoot string) bool {
	if ask.PathsUnsafe {
		return true
	}
	paths := ask.Paths
	if len(paths) == 0 {
		if ask.Kind != "search" || searchRoot == "" {
			return true
		}
		paths = []string{searchRoot}
	}
	return slices.ContainsFunc(paths, func(path string) bool {
		resolved, ok := resolvePath(path)
		if !ok || permission.IsSecretFile(path) || permission.IsSecretFile(resolved) {
			return true
		}
		return ask.Kind == "search" && holdsSecret(resolved, ask.Glob)
	})
}

// holdsSecret reports whether root is, or holds, a secret file that a search narrowed by filter can reach; so does a
// folder that cannot be looked through. Links below root are not followed.
func holdsSecret(root, filter string) bool {
	entries, found := 0, false
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		entries++
		if entries > maxSearchedEntries || !entry.IsDir() && permission.IsSecretFile(path) && permission.FilterMayMatch(filter, entry.Name()) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found || err != nil
}
