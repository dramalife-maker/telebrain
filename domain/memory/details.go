package memory

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"pkg/taipei"

	"telebrain/domain/entityref"
)

// Limits of the optional fields.
const (
	MaxTitleChars = 60
	MaxTagChars   = 30
	// displayChars is how much of the content stands in for a missing title.
	displayChars = 30
	// DayLayout is the form of an expiry date.
	DayLayout = "2006-01-02"
)

// Errors of the optional fields of a memory write.
var (
	ErrTitleTooLong = errors.New("memory title too long")
	ErrTagTooLong   = errors.New("memory tag too long")
	ErrExpiryFormat = errors.New("memory expiry is not a YYYY-MM-DD date")
	ErrNoChanges    = errors.New("memory update changes nothing")
)

// Today is the day of now in Taiwan, in DayLayout.
func Today(now time.Time) string { return now.In(taipei.Location).Format(DayLayout) }

// DisplayTitle is the title, or the first 30 characters of the content with "…" when cut; it is one line.
func (memory Memory) DisplayTitle() string {
	if memory.Title != "" {
		return memory.Title
	}
	characters := []rune(oneLine(memory.Content))
	if len(characters) <= displayChars {
		return string(characters)
	}
	return string(characters[:displayChars]) + "…"
}

// Expired reports whether the expiry day is before today (DayLayout); the expiry day itself still counts.
func (memory Memory) Expired(today string) bool {
	return memory.ExpiresAt != "" && memory.ExpiresAt < today
}

// Contains reports whether the title or the content holds keyword, whatever the letter case.
func (memory Memory) Contains(keyword string) bool {
	needle := strings.ToLower(keyword)
	return strings.Contains(strings.ToLower(memory.Title), needle) || strings.Contains(strings.ToLower(memory.Content), needle)
}

// untaggedHeading groups the memories without a tag.
const untaggedHeading = "未分類"

// FormatIndex writes the memories grouped by tag, tags in lexical order and the untagged last, ids ascending within a
// group as given. A titled memory is its title, any other its full content; "[全域]" marks a global one and an expiry
// day follows when set.
func FormatIndex(memories []Memory) string {
	groups := map[string][]string{}
	for _, stored := range memories {
		line := fmt.Sprintf("%s ", entityref.Format(entityref.Memory, stored.ID))
		if stored.IsGlobal() {
			line += "[全域] "
		}
		line += cmp.Or(stored.Title, stored.Content)
		if stored.ExpiresAt != "" {
			line += "（到 " + stored.ExpiresAt + "）"
		}
		groups[stored.Tag] = append(groups[stored.Tag], line)
	}
	tags := slices.Sorted(maps.Keys(groups))
	if len(tags) > 0 && tags[0] == "" {
		tags = append(tags[1:], "")
	}
	var lines []string
	for _, tag := range tags {
		lines = append(lines, "["+cmp.Or(tag, untaggedHeading)+"]")
		lines = append(lines, groups[tag]...)
	}
	return strings.Join(lines, "\n")
}

// Changes are the fields a write sets: nil leaves a field as it is and an empty string clears it.
// Content cannot be cleared. ClearHabitChat makes a habit apply to every chat.
type Changes struct {
	Content, Title, Tag, ExpiresAt *string
	ClearHabitChat                 bool
}

// IsEmpty reports whether no field is set.
func (changes Changes) IsEmpty() bool { return changes == (Changes{}) }

// Clean returns the changes trimmed, title and tag on one line, or the error of the first field that is refused.
func (changes Changes) Clean() (Changes, error) {
	cleaned := Changes{ClearHabitChat: changes.ClearHabitChat}
	if changes.Content != nil {
		content, err := CleanContent(*changes.Content)
		if err != nil {
			return Changes{}, err
		}
		cleaned.Content = &content
	}
	if changes.Title != nil {
		title := oneLine(*changes.Title)
		if utf8.RuneCountInString(title) > MaxTitleChars {
			return Changes{}, ErrTitleTooLong
		}
		cleaned.Title = &title
	}
	if changes.Tag != nil {
		tag := oneLine(*changes.Tag)
		if utf8.RuneCountInString(tag) > MaxTagChars {
			return Changes{}, ErrTagTooLong
		}
		cleaned.Tag = &tag
	}
	if changes.ExpiresAt != nil {
		day := strings.TrimSpace(*changes.ExpiresAt)
		if _, err := time.Parse(DayLayout, day); day != "" && err != nil {
			return Changes{}, ErrExpiryFormat
		}
		cleaned.ExpiresAt = &day
	}
	return cleaned, nil
}

// Apply returns the memory with the changes made.
func (changes Changes) Apply(memory Memory) Memory {
	for _, field := range []struct {
		value  *string
		target *string
	}{{changes.Content, &memory.Content}, {changes.Title, &memory.Title}, {changes.Tag, &memory.Tag}, {changes.ExpiresAt, &memory.ExpiresAt}} {
		if field.value != nil {
			*field.target = *field.value
		}
	}
	if changes.ClearHabitChat || memory.Tag != TagHabit {
		memory.HabitChatID = nil
	}
	return memory
}

// oneLine trims text and joins its lines with spaces.
func oneLine(text string) string {
	lines := strings.FieldsFunc(text, func(character rune) bool { return character == '\n' || character == '\r' })
	return strings.TrimSpace(strings.Join(lines, " "))
}

// minimumSimilarity is the lowest score of a similar memory.
const minimumSimilarity = 2

// Similar returns up to limit of the candidates that resemble target, by score and then id, both descending.
// The same non-empty tag scores 2 and every distinct character bigram the display titles share scores 1.
// The target itself, by id, is left out; which candidates the caller may see is the caller's choice.
func Similar(target Memory, candidates []Memory, limit int) []Memory {
	type scored struct {
		memory Memory
		score  int
	}
	var found []scored
	for _, candidate := range candidates {
		if candidate.ID == target.ID {
			continue
		}
		score := 0
		if target.Tag != "" && candidate.Tag == target.Tag {
			score = 2
		}
		score += SharedBigrams(target.DisplayTitle(), candidate.DisplayTitle())
		if score >= minimumSimilarity {
			found = append(found, scored{memory: candidate, score: score})
		}
	}
	slices.SortFunc(found, func(left, right scored) int {
		return cmp.Or(cmp.Compare(right.score, left.score), cmp.Compare(right.memory.ID, left.memory.ID))
	})
	result := make([]Memory, 0, min(limit, len(found)))
	for _, one := range found[:min(limit, len(found))] {
		result = append(result, one.memory)
	}
	return result
}

// SharedBigrams counts the distinct character bigrams two texts share, spaces and punctuation left out.
func SharedBigrams(left, right string) int {
	wanted, shared := bigrams(left), 0
	for bigram := range bigrams(right) {
		if wanted[bigram] {
			shared++
		}
	}
	return shared
}

// bigrams are the distinct pairs of neighbouring characters of text without its spaces and punctuation.
func bigrams(text string) map[[2]rune]bool {
	var characters []rune
	for _, character := range text {
		if !unicode.IsSpace(character) && !unicode.IsPunct(character) {
			characters = append(characters, character)
		}
	}
	result := map[[2]rune]bool{}
	for index := 1; index < len(characters); index++ {
		result[[2]rune{characters[index-1], characters[index]}] = true
	}
	return result
}
