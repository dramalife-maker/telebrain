// Package untrusted prepares text written by someone else (a chat message, the result of a short-lived agent) to be
// put inside a prompt of the resident brain or of an analysis.
package untrusted

import (
	"strings"
	"unicode"
)

// Sanitize drops angle brackets and turns control characters, U+2028 and U+2029 into spaces, so the text can neither
// close the block it is placed in nor start a new line of instructions.
func Sanitize(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, char := range text {
		switch {
		case char == '<' || char == '>':
		case char == ' ' || char == ' ' || unicode.IsControl(char):
			out.WriteByte(' ')
		default:
			out.WriteRune(char)
		}
	}
	return out.String()
}

// Block wraps text, sanitized, in the tag; the tag is written without brackets.
func Block(tag, text string) string {
	return "<" + tag + ">\n" + Sanitize(text) + "\n</" + tag + ">"
}

// SanitizeLines is Sanitize applied to each line: the line breaks stay, so a message keeps its layout.
func SanitizeLines(text string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		lines[index] = Sanitize(strings.TrimSuffix(line, "\r"))
	}
	return strings.Join(lines, "\n")
}

// LinesBlock wraps text, sanitized line by line, in the tag; the tag is written without brackets.
func LinesBlock(tag, text string) string {
	return "<" + tag + ">\n" + SanitizeLines(text) + "\n</" + tag + ">"
}
