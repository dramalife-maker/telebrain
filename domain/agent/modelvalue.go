package agent

import (
	"strconv"
	"strings"
)

const (
	// maxModelValueLength is the longest model or effort value.
	maxModelValueLength = 128
	// modelValuePunctuation are the characters other than ASCII letters and digits a model or effort value may hold.
	modelValuePunctuation = "._:/-[]"
)

// ModelValueRule says which model and effort values are accepted, for the text of a refusal.
var ModelValueRule = "只能用英數字與 . _ : / - [ ]，最多 " + strconv.Itoa(maxModelValueLength) + " 個字元"

// ValidModelValue reports whether value may be stored as a model or an effort; "" means none. These values reach the
// command line of an agent, so every place that stores one must check it.
func ValidModelValue(value string) bool {
	if len(value) > maxModelValueLength {
		return false
	}
	return strings.IndexFunc(value, func(character rune) bool {
		isLetterOrDigit := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9'
		return !isLetterOrDigit && !strings.ContainsRune(modelValuePunctuation, character)
	}) < 0
}
