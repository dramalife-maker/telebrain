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

// lookalikeAngles turns angle brackets into single angle quotation marks, which keep the look of a message such as
// "a<b" or "->" but cannot close a block.
var lookalikeAngles = strings.NewReplacer("<", "‹", ">", "›")

// QuoteLines prepares a message to be quoted with its layout: each line keeps its angle brackets as ‹ and › and is
// otherwise sanitized, and the line breaks stay.
func QuoteLines(text string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		lines[index] = Sanitize(lookalikeAngles.Replace(strings.TrimSuffix(line, "\r")))
	}
	return strings.Join(lines, "\n")
}

// LinesBlock wraps text, quoted line by line with QuoteLines, in the tag; the tag is written without brackets.
func LinesBlock(tag, text string) string {
	return "<" + tag + ">\n" + QuoteLines(text) + "\n</" + tag + ">"
}

// Instructions prepares text written by another agent that a prompt gives as instructions, outside any block: line
// breaks stay and \r before them goes; control characters, U+2028 and U+2029 become spaces; and a [ that starts a line,
// after its spaces, becomes ［, so no line can take the form of a bracketed header. Angle brackets stay.
func Instructions(text string) string {
	lines := strings.Split(text, "\n")
	for index, line := range lines {
		line = strings.Map(func(char rune) rune {
			if char == '\u2028' || char == '\u2029' || (char != '\t' && unicode.IsControl(char)) {
				return ' '
			}
			return char
		}, strings.TrimSuffix(line, "\r"))
		if rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), "["); found {
			line = line[:len(line)-len(rest)-1] + "［" + rest
		}
		lines[index] = line
	}
	return strings.Join(lines, "\n")
}

// Text is text written by someone else on its way into a prompt. Its field is unexported, so a builder that takes a
// Text cannot concatenate it: the text leaves only through Block, LinesBlock, Sanitized and Instructions.
type Text struct{ text string }

// Of is text written by someone else.
func Of(text string) Text { return Text{text: text} }

// Concat is the texts one after another.
func Concat(texts ...Text) Text {
	parts := make([]string, 0, len(texts))
	for _, text := range texts {
		parts = append(parts, text.text)
	}
	return Text{text: strings.Join(parts, "")}
}

// Block is untrusted.Block of the text.
func (text Text) Block(tag string) string { return Block(tag, text.text) }

// LinesBlock is untrusted.LinesBlock of the text.
func (text Text) LinesBlock(tag string) string { return LinesBlock(tag, text.text) }

// Sanitized is untrusted.Sanitize of the text.
func (text Text) Sanitized() string { return Sanitize(text.text) }

// Instructions is untrusted.Instructions of the text.
func (text Text) Instructions() string { return Instructions(text.text) }
