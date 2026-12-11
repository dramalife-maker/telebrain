package inbox

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Reason codes of a draft that is not sent automatically; they are stored and shown, never the text.
const (
	AutoDraftLength      = "length"
	AutoDraftNoQuestion  = "no_question"
	AutoDraftHandle      = "handle"
	AutoDraftLink        = "link"
	AutoDraftLongNumber  = "long_number"
	AutoDraftMoney       = "money"
	AutoDraftPlaceholder = "placeholder"
)

// PlaceholderMark opens a field of a draft the owner still has to fill in.
const PlaceholderMark = "[請填入"

// AutoDraftMaxChars is the longest draft that is sent without the owner.
const AutoDraftMaxChars = 500

var (
	// digitRun is digits with at most a single space or hyphen between two of them.
	digitRun = regexp.MustCompile(`\p{Nd}(?:[ \-]?\p{Nd})*`)
	// wholeDate is a year-month-day date written with hyphens.
	wholeDate = regexp.MustCompile(`^(?:19|20)\d\d-(?:1[0-2]|0?[1-9])-(?:3[01]|[12]\d|0?[1-9])$`)
)

// withoutDates replaces each date that stands on its own among the digits, which is no long number.
func withoutDates(text string) string {
	return digitRun.ReplaceAllStringFunc(text, func(run string) string {
		words := strings.Split(run, " ")
		for index, word := range words {
			if wholeDate.MatchString(word) {
				words[index] = "日期"
			}
		}
		return strings.Join(words, " ")
	})
}

// autoDraftRules are tried in this order on the normalized draft; the first that matches names the refusal.
var autoDraftRules = []struct {
	code    string
	pattern *regexp.Regexp
}{
	{AutoDraftHandle, regexp.MustCompile(`@[A-Za-z0-9_]`)},
	// a scheme, a www or t.me prefix, a name followed by a path, or a name under a common top level domain
	{AutoDraftLink, regexp.MustCompile(`(?i)https?://|www\.|t\.me/|[a-z0-9-]+\.[a-z]{2,}/|[a-z0-9-]+\.(?:com|net|org|io|tw|cn|jp|hk|sg|us|uk|me|co|app|dev|ai|xyz|info|biz|ly|gg|edu|gov)\b`)},
	// five or more digits, a single space or hyphen allowed between two of them; read without the dates
	{AutoDraftLongNumber, regexp.MustCompile(`\p{Nd}(?:[ \-]?\p{Nd}){4,}`)},
	// a currency symbol or word next to a number
	{AutoDraftMoney, regexp.MustCompile(`(?i)(?:\$|¥|\b(?:NT\$?|NTD|USD|US\$|RMB))\s?\p{Nd}|\p{Nd}\s?(?:元(?:[^老]|$)|塊|\$|¥|(?:NT\$?|NTD|USD|RMB)\b)`)},
}

// CheckAutoDraft decides whether a reply draft may be sent without the owner; it returns the empty string or the reason
// code. The checks read the draft normalized (NFKC), without format characters such as zero-width spaces, and trimmed,
// so disguised digits, at-signs and currency signs are seen for what they are.
func CheckAutoDraft(draft string) string {
	text := strings.TrimSpace(strings.Map(func(character rune) rune {
		if unicode.Is(unicode.Cf, character) {
			return -1
		}
		return character
	}, norm.NFKC.String(draft)))
	switch length := utf8.RuneCountInString(text); {
	case length < 1 || length > AutoDraftMaxChars:
		return AutoDraftLength
	case !strings.Contains(text, "?"):
		return AutoDraftNoQuestion
	case strings.Contains(text, PlaceholderMark):
		return AutoDraftPlaceholder
	}
	for _, rule := range autoDraftRules {
		subject := text
		if rule.code == AutoDraftLongNumber {
			subject = withoutDates(text)
		}
		if rule.pattern.MatchString(subject) {
			return rule.code
		}
	}
	return ""
}

// autoDraftReasons say in words why a draft was not sent.
var autoDraftReasons = map[string]string{
	AutoDraftLength:      "草稿超過 500 字或是空的",
	AutoDraftNoQuestion:  "草稿沒有問句",
	AutoDraftHandle:      "含帳號或 email",
	AutoDraftLink:        "含網址或網域",
	AutoDraftLongNumber:  "含 5 位以上的數字",
	AutoDraftMoney:       "含金額",
	AutoDraftPlaceholder: "還有未填的 [請填入…]",
}

// AutoDraftReason is why a draft with the code was not sent, in words; false for a code that is none of the draft's.
func AutoDraftReason(code string) (string, bool) {
	words, found := autoDraftReasons[code]
	return words, found
}
