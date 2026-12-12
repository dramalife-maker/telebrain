// Package heartbeat holds the rules of the heartbeat: the checklist file the brain is woken for, the prompt it gets and
// which replies stay silent.
package heartbeat

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// File is the name of the checklist file in the brain's working directory.
	File = "HEARTBEAT.md"
	// Token is the reply that says there is nothing to report.
	Token = "HEARTBEAT_OK"
	// SilentRemainderMax is how many characters may remain of a reply, besides Token, for it to stay silent.
	SilentRemainderMax = 300
	// NewFileHeading is the first line of a checklist file the add tool creates.
	NewFileHeading = "# Heartbeat"

	// promptPreamble starts the prompt of a checklist turn; what the run is and its silent exit open the run before it.
	promptPreamble = "[heartbeat] 嚴格依照下列 HEARTBEAT.md 清單逐項檢查並處理。"
)

// IsEmptyChecklist reports whether a checklist file has nothing to check: it is empty or blank, or every line is a
// heading, a blank line or a list item without text.
func IsEmptyChecklist(content string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rest, isItem := itemRest(line)
		if !isItem {
			return false
		}
		rest = strings.TrimSpace(rest)
		for _, mark := range []string{"[ ]", "[x]", "[X]"} {
			if trimmed, found := strings.CutPrefix(rest, mark); found {
				rest = trimmed
				break
			}
		}
		if strings.TrimSpace(rest) != "" {
			return false
		}
	}
	return true
}

// itemRest is the text after the bullet of a "- " or "* " item, or "" for a bare bullet.
func itemRest(line string) (string, bool) {
	for _, bullet := range []string{"- ", "* "} {
		if rest, found := strings.CutPrefix(line, bullet); found {
			return rest, true
		}
	}
	if line == "-" || line == "*" {
		return "", true
	}
	return "", false
}

// BuildPrompt is the prompt of a heartbeat turn: the preamble and the checklist.
func BuildPrompt(checklist string) string {
	return promptPreamble + "\n\n" + checklist
}

// IsSilentReply reports whether a reply is not sent: one with files is always sent; one that holds Token is silent when
// at most SilentRemainderMax characters remain after Token is taken out.
func IsSilentReply(text string, hasFiles bool) bool {
	if hasFiles || !strings.Contains(text, Token) {
		return false
	}
	return utf8.RuneCountInString(strings.TrimSpace(strings.ReplaceAll(text, Token, ""))) <= SilentRemainderMax
}

// itemText is the text of a "- " item that has text; false for any other line.
func itemText(line string) (string, bool) {
	rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), "- ")
	rest = strings.TrimSpace(rest)
	return rest, found && rest != ""
}

// ListItems are the items of a checklist file in file order.
func ListItems(content string) []string {
	var items []string
	for line := range strings.SplitSeq(content, "\n") {
		if text, isItem := itemText(strings.TrimRight(line, "\r")); isItem {
			items = append(items, text)
		}
	}
	return items
}

// NormalizeItem is an item with its blanks and line breaks folded into single spaces; false for a blank one.
func NormalizeItem(text string) (string, bool) {
	joined := strings.Join(strings.Fields(text), " ")
	return joined, joined != ""
}

// ErrEmptyItem is an item without text.
var ErrEmptyItem = errors.New("項目內容不能是空的。")

// AddItem appends "- item" to a checklist file; an item that is already there leaves the file as it is and exists is
// true. missing is a file that does not exist yet: the new file starts with NewFileHeading.
func AddItem(content string, missing bool, text string) (updated, item string, exists bool, err error) {
	item, isText := NormalizeItem(text)
	if !isText {
		return "", "", false, ErrEmptyItem
	}
	for _, known := range ListItems(content) {
		if known == item {
			return content, item, true, nil
		}
	}
	updated = content
	if missing {
		updated = NewFileHeading + "\n"
	}
	if updated != "" && !strings.HasSuffix(updated, "\n") {
		updated += "\n"
	}
	return updated + "- " + item + "\n", item, false, nil
}

// RemoveItem deletes the item a selector names: its number counted from 1, or its exact text. It returns the new file
// and the removed text.
func RemoveItem(content, selector string) (updated, removed string, err error) {
	selector = strings.TrimSpace(selector)
	items := ListItems(content)
	target := -1
	if number, parseErr := strconv.Atoi(selector); parseErr == nil && number >= 1 && number <= len(items) {
		target = number - 1
	} else {
		for index, item := range items {
			if item == selector {
				target = index
				break
			}
		}
	}
	if target < 0 {
		return "", "", fmt.Errorf("找不到清單項目 %q。", selector)
	}
	seen := 0
	var kept []string
	for line := range strings.SplitSeq(strings.TrimSuffix(content, "\n"), "\n") {
		if text, isItem := itemText(strings.TrimRight(line, "\r")); isItem {
			if seen == target {
				removed = text
				seen++
				continue
			}
			seen++
		}
		kept = append(kept, line)
	}
	updated = strings.Join(kept, "\n")
	if len(kept) > 0 {
		updated += "\n"
	}
	return updated, removed, nil
}
