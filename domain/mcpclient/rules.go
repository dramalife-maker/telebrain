package mcpclient

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of what a client is stored with.
const (
	NameMaxChars = 40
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
