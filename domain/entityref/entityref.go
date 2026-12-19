// Package entityref is the one place that knows how the ids of todos, schedules, advice, followups, memories, projects and
// studios are shown (a letter, a hyphen and the integer: T-42) and read back. Stored ids stay integers.
package entityref

import (
	"fmt"
	"strconv"
	"strings"
)

// Kind is a type of entity that has an id.
type Kind int

// The kinds. The letter and the Chinese name of each are in kinds.
const (
	Todo Kind = iota
	Schedule
	Advice
	Followup
	Memory
	Project
	Studio
	HomeMessage
)

type description struct {
	letter string
	name   string
}

// kinds is the table of letters and names, in the order of the Kind constants. views/js/shared/entity-ref.js holds the
// same table; Table is the text both are compared by.
var kinds = [...]description{
	Todo:     {"T", "待辦"},
	Schedule: {"S", "排程"},
	Advice:   {"A", "建議"},
	Followup: {"F", "followup"},
	Memory:   {"M", "記憶"},
	Project:  {"P", "專案"},
	Studio:   {"W", "工作室"},
	// HomeMessage is a message the owner wrote in the main conversation.
	HomeMessage: {"H", "主場訊息"},
}

// Letter is the uppercase letter of the kind.
func (kind Kind) Letter() string { return kinds[kind].letter }

// Name is the name of the kind in messages.
func (kind Kind) Name() string { return kinds[kind].name }

// Table is the letters and names of every kind as one text: "T:待辦;S:排程;…".
func Table() string {
	parts := make([]string, len(kinds))
	for index, entry := range kinds {
		parts[index] = entry.letter + ":" + entry.name
	}
	return strings.Join(parts, ";")
}

// Format is the id as shown to people and AIs: T-42.
func Format(kind Kind, id int64) string {
	return kind.Letter() + "-" + strconv.FormatInt(id, 10)
}

// MismatchError is the id of another kind given where Want is expected.
type MismatchError struct {
	// Given is the kind the letter of the input names.
	Given Kind
	// Want is the kind the caller expects.
	Want Kind
	// ID is the number of the input.
	ID int64
}

// Error implements error: "S-3 是排程編號，這裡要待辦編號（T-…）".
func (err *MismatchError) Error() string {
	return fmt.Sprintf("%s 是%s編號，這裡要%s編號（%s-…）", Format(err.Given, err.ID), err.Given.Name(), err.Want.Name(), err.Want.Letter())
}

// Parse reads an id of the kind: <letter>-N in either case, #N or N, around which spaces are ignored; N must be a
// positive integer. The letter of another kind is a *MismatchError; anything else that is not an id is an error that
// names the input.
func Parse(kind Kind, input string) (int64, error) {
	text := strings.TrimSpace(input)
	unrecognized := fmt.Errorf("無法辨識的%s編號：%s", kind.Name(), input)
	digits := text
	var given *Kind
	switch {
	case strings.HasPrefix(text, "#"):
		digits = text[1:]
	case len(text) >= 2 && text[1] == '-':
		found, isKnown := kindOfLetter(text[:1])
		if !isKnown {
			return 0, unrecognized
		}
		given, digits = &found, text[2:]
	}
	id, ok := positiveInteger(digits)
	if !ok {
		return 0, unrecognized
	}
	if given != nil && *given != kind {
		return 0, &MismatchError{Given: *given, Want: kind, ID: id}
	}
	return id, nil
}

func kindOfLetter(letter string) (Kind, bool) {
	for index, entry := range kinds {
		if strings.EqualFold(entry.letter, letter) {
			return Kind(index), true
		}
	}
	return 0, false
}

// positiveInteger reads digits only, no sign, and refuses 0 and what does not fit an int64.
func positiveInteger(text string) (int64, bool) {
	if text == "" || strings.Trim(text, "0123456789") != "" {
		return 0, false
	}
	number, err := strconv.ParseInt(text, 10, 64)
	return number, err == nil && number > 0
}
