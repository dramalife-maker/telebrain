package inbox

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Reason codes of a question that failed the checks; they are stored and shown, never the text.
const (
	AutoQuestionLength   = "length"
	AutoQuestionNewline  = "newline"
	AutoQuestionDigits   = "digits"
	AutoQuestionChars    = "chars"
	AutoQuestionNumerals = "numerals"
	AutoQuestionMarks    = "question_mark"
)

const (
	autoQuestionMaxChars  = 120
	autoQuestionMaxLatin  = 20
	autoQuestionMaxNumRun = 2
	// chineseNumerals are the characters of a number written in Chinese; a run of three or more is refused.
	chineseNumerals = "〇零一二三四五六七八九十百千萬億兩壹貳參肆伍陸柒捌玖拾佰仟"
)

// fullWidthMarks are the punctuation marks a question may hold; NFKC turns the four of them that have a compatibility
// form into ASCII, so the check reads that form and the result is put back in full width.
var fullWidthMarks = strings.NewReplacer(",", "，", "?", "？", "!", "！", "(", "（", ")", "）")

// CheckAutoQuestion decides whether a rewritten question may be sent. The text is normalized (NFKC) and trimmed first, so
// disguised characters (full-width digits and at-signs, circled numbers, compatibility forms) are seen for what they are.
// It returns the question as it would be sent and an empty code, or an empty question and the reason code.
func CheckAutoQuestion(text string) (string, string) {
	normalized := strings.TrimSpace(norm.NFKC.String(text))
	if length := utf8.RuneCountInString(normalized); length < 1 || length > autoQuestionMaxChars {
		return "", AutoQuestionLength
	}
	if strings.ContainsAny(normalized, "\n\r\u2028\u2029") {
		return "", AutoQuestionNewline
	}
	latin, run := 0, 0
	for _, character := range normalized {
		isNumeral := strings.ContainsRune(chineseNumerals, character)
		if unicode.IsDigit(character) || (unicode.IsNumber(character) && !isNumeral) {
			return "", AutoQuestionDigits
		}
		switch {
		case isNumeral:
			run++
		default:
			run = 0
		}
		if run > autoQuestionMaxNumRun {
			return "", AutoQuestionNumerals
		}
		if (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z') {
			latin++
		}
	}
	if latin > autoQuestionMaxLatin {
		return "", AutoQuestionChars
	}
	question := fullWidthMarks.Replace(normalized)
	for _, character := range question {
		if !autoQuestionCharacter(character) {
			return "", AutoQuestionChars
		}
	}
	if strings.Count(question, "？") != 1 || !strings.HasSuffix(question, "？") {
		return "", AutoQuestionMarks
	}
	return question, ""
}

// autoQuestionCharacter is whether a character may be in a question: CJK characters, the full-width marks, a space and a
// Latin letter (the count of letters is checked apart).
func autoQuestionCharacter(character rune) bool {
	switch {
	case character == ' ', strings.ContainsRune("，、。？！「」（）ー", character):
		return true
	case character >= 'a' && character <= 'z', character >= 'A' && character <= 'Z':
		return true
	}
	return unicode.In(character, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

// LastQuestionLine is the last non-blank line of a generated answer, trimmed, or empty when every line is blank; what
// comes before it is neither checked nor sent.
func LastQuestionLine(text string) string {
	lines := strings.FieldsFunc(text, func(character rune) bool { return character == '\n' || character == '\r' })
	for index := len(lines) - 1; index >= 0; index-- {
		if line := strings.TrimSpace(lines[index]); line != "" {
			return line
		}
	}
	return ""
}
