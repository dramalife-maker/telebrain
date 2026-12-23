package inbox

import (
	"fmt"
	"regexp"
	"slices"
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

// The sizes from which the digits of a draft are taken for a phone, account or order number.
const (
	// digitsMax counts the Arabic digits of the whole draft, dates and times aside.
	digitsMax = 5
	// numeralsMax counts Chinese numerals in a row, and the digits of a group mixing them with Arabic ones.
	numeralsMax = 4
	// datesMax is how many dates and times of a draft are left out of the digit count.
	datesMax = 2
)

const (
	// chineseNumerals are the characters a number is spelled with, the formal and simplified forms included.
	chineseNumerals = `〇○零一二三四五六七八九十百千萬億兆两兩幺壹貳參叁叄肆伍陸柒捌玖拾佰仟万亿贰陆`
	// currencyMarks name a currency or a unit of money wherever they stand.
	currencyMarks = `美元|美金|新台幣|新臺幣|台幣|臺幣|日圓|日幣|人民幣|港幣|歐元|英鎊|百萬|元|圓|円|塊|萬|千|\$|¥|€|£`
	// currencyCodes are currency names written in Latin letters, which must not continue another word.
	currencyCodes = `USD|NTD|NT|TWD|RMB|JPY|EUR|HKD|USDT|USDC|BTC|ETH|bucks?|dollars?`
	// anyNumber is a digit or a Chinese numeral.
	anyNumber = `[\p{Nd}` + chineseNumerals + `]`
	// topLevelDomains are the endings a bare name is taken for a domain with.
	topLevelDomains = `com|net|org|io|tw|cn|jp|hk|sg|us|uk|me|co|app|dev|ai|xyz|info|biz|ly|gg|edu|gov`
)

var (
	// dateOrTime is a year-month-day date or an HH:MM time of day.
	dateOrTime = regexp.MustCompile(`(?:19|20)\d\d[-/.](?:1[0-2]|0?[1-9])[-/.](?:3[01]|[12]\d|0?[1-9])|(?:2[0-3]|[01]?\d):[0-5]\d`)
	// adverb is 萬一 or 千萬; beforeAmount and afterAmount tell whether a number or currency touches one.
	adverb       = regexp.MustCompile(`萬一|千萬`)
	beforeAmount = regexp.MustCompile(`(?i)(?:` + anyNumber + `|` + currencyMarks + `|\b(?:` + currencyCodes + `))\s*$`)
	afterAmount  = regexp.MustCompile(`(?i)^\s*(?:` + anyNumber + `|` + currencyMarks + `|(?:` + currencyCodes + `)\b)`)
	// numeralRun is Chinese numerals in a row, spaces aside.
	numeralRun = regexp.MustCompile(`[` + chineseNumerals + `](?:\s*[` + chineseNumerals + `])*`)
	// numberGroup is digits and Chinese numerals with no other letter between them.
	numberGroup = regexp.MustCompile(anyNumber + `(?:[^\p{L}]*` + anyNumber + `)*`)

	handlePattern = regexp.MustCompile(`@[A-Za-z0-9_]|(?i)[(\[]\s*at\s*[)\]]`)
	// emailPattern is looked for in the spelled-out readings of the text only.
	emailPattern = regexp.MustCompile(`(?i)[a-z0-9_]@(?:[a-z0-9-]+\.)+(?:` + topLevelDomains + `)`)
	// a scheme, a www or t.me prefix, a name followed by a path, or a name under a common top level domain
	linkPattern = regexp.MustCompile(`(?i)https?://|www\.|t\.me/|[a-z0-9-]+\.[a-z]{2,}/|[a-z0-9-]+\.(?:` + topLevelDomains + `)\b`)

	spelledAt  = regexp.MustCompile(`(?i)\(\s*at\s*\)|\[\s*at\s*\]|\s+at\s+`)
	spelledDot = regexp.MustCompile(`(?i)\(\s*dot\s*\)|\[\s*dot\s*\]|\s+dot\s+`)
	spacedDot  = regexp.MustCompile(`[\s\p{Z}]*\.[\s\p{Z}]*`)
	anySpace   = regexp.MustCompile(`[\s\p{Z}]+`)

	// a currency mark or code next to a number, on either side
	moneyPattern = regexp.MustCompile(`(?i)(?:` + currencyMarks + `|\b(?:` + currencyCodes + `))\s*` + anyNumber +
		`|` + anyNumber + `\s*(?:` + currencyMarks + `|(?:` + currencyCodes + `)\b)`)
)

// addressReadings are the readings of the text an address is looked for in: with at and dot spelled out turned into
// their signs and the ideographic full stop into a dot, once without the spaces around dots and once without any space.
func addressReadings(text string) []string {
	spelled := spelledDot.ReplaceAllString(spelledAt.ReplaceAllString(text, "@"), ".")
	spelled = strings.ReplaceAll(spelled, "。", ".")
	return []string{spacedDot.ReplaceAllString(spelled, "."), anySpace.ReplaceAllString(spelled, "")}
}

func hasHandle(text string) bool {
	return handlePattern.MatchString(text) || slices.ContainsFunc(addressReadings(text), emailPattern.MatchString)
}

func hasLink(text string) bool {
	return linkPattern.MatchString(text) || slices.ContainsFunc(addressReadings(text), linkPattern.MatchString)
}

// masked replaces by mask the matches of pattern that alone accepts, given the text before and after each, at most limit
// of them; a negative limit is none.
func masked(text string, pattern *regexp.Regexp, mask string, limit int, alone func(before, after string) bool) string {
	var kept strings.Builder
	end := 0
	for _, found := range pattern.FindAllStringIndex(text, -1) {
		if limit == 0 || !alone(text[:found[0]], text[found[1]:]) {
			continue
		}
		limit--
		kept.WriteString(text[end:found[0]])
		kept.WriteString(mask)
		end = found[1]
	}
	kept.WriteString(text[end:])
	return kept.String()
}

// withoutDates takes the first dates and times that no further digit touches out of the digit count.
func withoutDates(text string) string {
	return masked(text, dateOrTime, "日", datesMax, func(before, after string) bool {
		last, _ := utf8.DecodeLastRuneInString(before)
		first, _ := utf8.DecodeRuneInString(after)
		return !unicode.IsDigit(last) && !unicode.IsDigit(first)
	})
}

// withoutAdverbs takes out 萬一 and 千萬 where they are words, no number or currency touching them.
func withoutAdverbs(text string) string {
	return masked(text, adverb, "若", -1, func(before, after string) bool {
		return !beforeAmount.MatchString(before) && !afterAmount.MatchString(after)
	})
}

// hasLongNumber counts instead of reading how the number is separated: the digits of the whole text, Chinese numerals in
// a row, and the digits of each group mixing both.
func hasLongNumber(text string) bool {
	read := withoutDates(text)
	digits := func(part string) (arabic, chinese int) {
		for _, character := range part {
			switch {
			case unicode.IsDigit(character):
				arabic++
			case strings.ContainsRune(chineseNumerals, character):
				chinese++
			}
		}
		return arabic, chinese
	}
	if arabic, _ := digits(read); arabic >= digitsMax {
		return true
	}
	if slices.ContainsFunc(numeralRun.FindAllString(read, -1), func(run string) bool {
		_, chinese := digits(run)
		return chinese >= numeralsMax
	}) {
		return true
	}
	return slices.ContainsFunc(numberGroup.FindAllString(read, -1), func(group string) bool {
		arabic, chinese := digits(group)
		return arabic > 0 && chinese > 0 && arabic+chinese >= numeralsMax
	})
}

// autoDraftRules are tried in this order on the normalized draft; the first that holds names the refusal.
var autoDraftRules = []struct {
	code  string
	holds func(text string) bool
}{
	{AutoDraftHandle, hasHandle},
	{AutoDraftLink, hasLink},
	{AutoDraftLongNumber, hasLongNumber},
	{AutoDraftMoney, moneyPattern.MatchString},
}

// CheckAutoDraft decides whether a reply draft may be sent without the owner; it returns the empty string or the reason
// code. The checks read the draft normalized (NFKC), without format characters such as zero-width spaces, and trimmed,
// so disguised digits, at-signs and currency signs are seen for what they are. A doubtful draft is refused: the owner is
// told and can send it.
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
	text = withoutAdverbs(text)
	for _, rule := range autoDraftRules {
		if rule.holds(text) {
			return rule.code
		}
	}
	return ""
}

// autoDraftReasons say in words why a draft was not sent.
var autoDraftReasons = map[string]string{
	AutoDraftLength:      fmt.Sprintf("草稿超過 %d 字或是空的", AutoDraftMaxChars),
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
