// Package changelog reads the release notes of the CHANGELOG file, which follows Keep a Changelog.
package changelog

import "strings"

// Release is one released version; Date is nil when the heading carries none.
type Release struct {
	Version  string    `json:"version"`
	Date     *string   `json:"date"`
	Sections []Section `json:"sections"`
}

// Section is a group of notes such as 新增 or 修正.
type Section struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}

const unreleased = "Unreleased"

// sectionTitles are the Keep a Changelog categories in the language of the console.
var sectionTitles = map[string]string{
	"Added": "新增", "Changed": "變更", "Fixed": "修正", "Removed": "移除", "Security": "安全", "Deprecated": "即將移除",
}

// Parse reads the releases, newest first as the file lists them. The text before the first release and the Unreleased
// release are skipped; a note that continues on an indented line joins the note above it.
func Parse(markdown string) []Release {
	releases := []Release{}
	var current *Release
	var section *Section
	flushSection := func() {
		if current != nil && section != nil && section.Title != "" {
			current.Sections = append(current.Sections, *section)
		}
		section = nil
	}
	flushRelease := func() {
		flushSection()
		if current != nil && current.Version != unreleased {
			releases = append(releases, *current)
		}
		current = nil
	}
	for _, raw := range strings.Split(markdown, "\n") {
		line := strings.TrimRight(raw, " \t\r")
		if version, date, isRelease := releaseHeading(line); isRelease {
			flushRelease()
			current = &Release{Version: version, Date: date, Sections: []Section{}}
			continue
		}
		if current == nil {
			continue
		}
		if name, isSection := strings.CutPrefix(line, "### "); isSection && strings.TrimSpace(name) != "" {
			flushSection()
			section = &Section{Title: sectionTitle(strings.TrimSpace(name)), Items: []string{}}
			continue
		}
		if isLinkDefinition(line) {
			continue
		}
		if item, isItem := strings.CutPrefix(line, "- "); isItem {
			if section == nil {
				section = &Section{Items: []string{}}
			}
			section.Items = append(section.Items, strings.TrimSpace(item))
			continue
		}
		if isContinuation(line) && section != nil && len(section.Items) > 0 {
			last := len(section.Items) - 1
			section.Items[last] += " " + strings.TrimSpace(line)
		}
	}
	flushRelease()
	return releases
}

// releaseHeading reads "## [version] - date".
func releaseHeading(line string) (version string, date *string, ok bool) {
	rest, found := strings.CutPrefix(line, "## [")
	if !found {
		return "", nil, false
	}
	end := strings.Index(rest, "]")
	if end < 0 {
		return "", nil, false
	}
	version = strings.TrimSpace(rest[:end])
	if version == "" {
		return "", nil, false
	}
	if after, hasDash := strings.CutPrefix(strings.TrimSpace(rest[end+1:]), "-"); hasDash {
		if text := strings.TrimSpace(after); text != "" {
			date = &text
		}
	}
	return version, date, true
}

func sectionTitle(name string) string {
	if title, isMapped := sectionTitles[name]; isMapped {
		return title
	}
	return name
}

func isContinuation(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	return line != "" && trimmed != line && !strings.HasPrefix(trimmed, "-") && !strings.HasPrefix(trimmed, "#")
}

// isLinkDefinition reports whether line is a "[label]: url" link definition, which the end of the file holds.
func isLinkDefinition(line string) bool {
	rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), "[")
	if !found {
		return false
	}
	end := strings.Index(rest, "]")
	return end >= 0 && strings.HasPrefix(strings.TrimLeft(rest[end+1:], " \t"), ":")
}
