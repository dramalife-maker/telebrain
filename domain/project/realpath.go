package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// maxLinkHops bounds how many links one path may lead through.
const maxLinkHops = 32

// RealPath is the final path of an absolute path: the deepest existing ancestor is resolved through symbolic links and
// junctions and the rest follows it. A path with .. must exist; a path through a link to a volume without a drive
// letter has none. Junctions are followed one at a time, so a path through more than maxLinkHops of them has none;
// symbolic links are followed by filepath.EvalSymlinks, which gives up after 255 of them.
func RealPath(path string) (string, bool) {
	resolved, ok := evaluatePath(path)
	for hops := 0; ok && hops <= maxLinkHops; hops++ {
		next, linked := followLink(resolved)
		if !linked {
			return resolved, true
		}
		resolved, ok = evaluatePath(next)
	}
	return "", false
}

// followLink replaces the first junction or symbolic link on path with its target; linked is false when there is none.
// filepath.EvalSymlinks leaves junctions in place and fails on a path that goes through one. The target of a link to a
// volume without a drive letter is blank.
func followLink(path string) (next string, linked bool) {
	separator := string(filepath.Separator)
	volume := filepath.VolumeName(path)
	parts := strings.Split(strings.TrimPrefix(path[len(volume):], separator), separator)
	current := volume + separator
	for index, part := range parts {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			break
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
			continue
		}
		target, err := os.Readlink(current)
		if err != nil {
			// a reparse point that leads nowhere else, such as a cloud file
			continue
		}
		if strings.HasPrefix(target, `\??\`) || strings.HasPrefix(target, `\\?\Volume`) {
			return "", true
		}
		target = stripVerbatim(target)
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(current), target)
		}
		return filepath.Join(append([]string{target}, parts[index+1:]...)...), true
	}
	return "", false
}

// evaluatePath is RealPath for a path without junctions; it leaves the junctions it finds in place.
func evaluatePath(path string) (string, bool) {
	if !filepath.IsAbs(path) {
		return "", false
	}
	if slices.Contains(strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' }), "..") {
		real, err := filepath.EvalSymlinks(path)
		return stripVerbatim(real), err == nil
	}
	existing, tail := filepath.Clean(path), []string(nil)
	for {
		if real, err := filepath.EvalSymlinks(existing); err == nil {
			slices.Reverse(tail)
			return filepath.Join(append([]string{stripVerbatim(real)}, tail...)...), true
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return "", false
		}
		tail = append(tail, filepath.Base(existing))
		existing = parent
	}
}

// stripVerbatim turns \\?\C:\x into C:\x; a UNC path stays as it is.
func stripVerbatim(path string) string {
	if rest, found := strings.CutPrefix(path, `\\?\`); found && !strings.HasPrefix(rest, `UNC\`) {
		return rest
	}
	return path
}
