package mcpclient

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"telebrain/domain/memory"
)

// Limits of what a client is stored with.
const (
	NameMaxChars = 40
	TagMaxChars  = 30
	MaxTags      = 10
)

// InvalidError is a client the owner asked for that breaks a rule; Message is shown to the owner.
type InvalidError struct{ Message string }

// Error implements error.
func (invalid *InvalidError) Error() string { return invalid.Message }

// CleanName is the name trimmed: 1 to NameMaxChars characters.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", &InvalidError{"名稱不能空白"}
	case utf8.RuneCountInString(name) > NameMaxChars:
		return "", &InvalidError{"名稱最多 " + strconv.Itoa(NameMaxChars) + " 字"}
	}
	return name, nil
}

// CleanTools are the tools sorted without repeats; every one must be among available.
func CleanTools(tools, available []string) ([]string, error) {
	cleaned := slices.Clone(tools)
	for _, tool := range cleaned {
		if !slices.Contains(available, tool) {
			return nil, &InvalidError{"沒有這個工具：" + tool}
		}
	}
	slices.Sort(cleaned)
	return slices.Compact(cleaned), nil
}

// CleanTags are the memory tags a client may read, trimmed, sorted and without repeats: at most MaxTags of 1 to
// TagMaxChars characters each, never memory.TagHabit.
func CleanTags(tags []string) ([]string, error) {
	cleaned := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		switch {
		case tag == "":
			return nil, &InvalidError{"標籤不能空白"}
		case utf8.RuneCountInString(tag) > TagMaxChars:
			return nil, &InvalidError{"標籤「" + tag + "」超過 " + strconv.Itoa(TagMaxChars) + " 字"}
		case tag == memory.TagHabit:
			return nil, &InvalidError{"「" + memory.TagHabit + "」標籤不能分享給外部 AI"}
		}
		cleaned = append(cleaned, tag)
	}
	slices.Sort(cleaned)
	cleaned = slices.Compact(cleaned)
	if len(cleaned) > MaxTags {
		return nil, &InvalidError{"標籤最多 " + strconv.Itoa(MaxTags) + " 個"}
	}
	return cleaned, nil
}
