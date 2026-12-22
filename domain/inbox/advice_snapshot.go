package inbox

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// recordTextChars is the rune limit of the text of one snapshot line.
const recordTextChars = 1000

// senderChars is the rune limit of the sender name of one snapshot line.
const senderChars = 128

// ThreadKey is the forum topic of the record; "" when it has none.
func (r Record) ThreadKey() string {
	if r.ThreadID == nil {
		return ""
	}
	return *r.ThreadID
}

// SourceRef is the reference of the record as an advice source.
func (r Record) SourceRef() SourceRef {
	return SourceRef{ChatID: r.ChatID, ThreadKey: r.ThreadKey(), MessageID: r.MessageID}
}

// HasText reports whether the record has text other than whitespace.
func (r Record) HasText() bool {
	return r.Text != nil && !blank(*r.Text)
}

// photoMark stands in a snapshot for a photo without text.
const photoMark = "[圖片]"

// IsPhoto reports whether the record carries a photo.
func (r Record) IsPhoto() bool {
	return r.Media != nil && r.Media.Kind == "photo"
}

// Analyzable reports whether the record gives the advice something to judge: text other than whitespace, or a photo.
func (r Record) Analyzable() bool {
	return r.HasText() || r.IsPhoto()
}

// shownText is the text of the record in the inputs of the advice: its own, or the photo mark.
func (r Record) shownText() string {
	switch {
	case r.IsPhoto() && !r.HasText():
		return photoMark
	case r.Text != nil:
		return *r.Text
	default:
		return ""
	}
}

// compareRecords orders records by date text, then message id.
func compareRecords(a, b *Record) int {
	if byDate := cmp.Compare(a.Date, b.Date); byDate != 0 {
		return byDate
	}
	return cmp.Compare(a.MessageID, b.MessageID)
}

// InboundSenders are the names of the others who wrote among records, as an alias mark compares them.
func InboundSenders(records []Record) []string {
	var names []string
	for _, record := range records {
		if record.Direction == In && record.From != nil {
			names = append(names, *record.From)
		}
	}
	return names
}

// addressMark says how an incoming record is addressed to the owner; empty when it is not. An alias is uncertain when
// another sender of senders has a name that holds it.
func (r Record) addressMark(senders []string) string {
	if r.Direction == Out || r.ToOwner == nil {
		return ""
	}
	switch r.ToOwner.Kind {
	case AddressedByMention:
		return "（@你）"
	case AddressedByReply:
		return "（回覆你）"
	case AddressedByAlias:
		alias, lower := sanitizeUntrustedField(r.ToOwner.Alias), strings.ToLower(r.ToOwner.Alias)
		namesake := slices.ContainsFunc(senders, func(sender string) bool {
			return (r.From == nil || sender != *r.From) && strings.Contains(strings.ToLower(sender), lower)
		})
		if namesake {
			return "（提到「" + alias + "」，群組裡有同名的人）"
		}
		return "（提到你：" + alias + "）"
	case AddressedByLeadIn:
		return "（同一人接著點名你）"
	default:
		return ""
	}
}

// plainParentheses turns full-width parentheses into plain ones.
var plainParentheses = strings.NewReplacer("（", "(", "）", ")")

// snapshotField is a text as a snapshot line carries it: sanitised and without full-width parentheses, which only the
// address marks use.
func snapshotField(text string) string { return plainParentheses.Replace(sanitizeUntrustedField(text)) }

// headCharacters turns the parentheses and colons, of either width, into spaces.
var headCharacters = strings.NewReplacer("（", " ", "）", " ", "(", " ", ")", " ", "：", " ", ":", " ")

// snapshotSender is a name as a snapshot line carries it: sanitised, without the characters the head of the line and
// the address marks are made of and at most senderChars runes; "unknown" without a name.
func snapshotSender(name *string) string {
	if name != nil {
		if cleaned := strings.TrimSpace(headCharacters.Replace(sanitizeUntrustedField(*name))); cleaned != "" {
			return takeRunes(cleaned, senderChars)
		}
	}
	return "unknown"
}

// FormatLine is the snapshot line "[date] from sender (ID: n, inbound|outbound): text", with the address mark of the
// record before the colon; senders are the names InboundSenders gives of the records it belongs to. The sender passes
// through snapshotSender and the text through snapshotField, so a line is one line and holds no angle bracket. Text longer
// than maxTextLen runes is cut there and followed by " [TRUNCATED]".
func (r Record) FormatLine(maxTextLen int, senders ...string) string {
	direction := "inbound"
	if r.Direction == Out {
		direction = "outbound"
	}
	text := snapshotField(r.shownText())
	if runeCount(text) > maxTextLen {
		text = takeRunes(text, maxTextLen) + " [TRUNCATED]"
	}
	return fmt.Sprintf("[%s] from %s (ID: %d, %s)%s: %s", r.Date, snapshotSender(r.From), r.MessageID, direction, r.addressMark(senders), text)
}

// BoundedLine is the snapshot line within budget runes, with the text at most 1000 runes. ok is false when the budget
// leaves no room for any text.
func (r Record) BoundedLine(budget int, senders ...string) (line string, ok bool) {
	overhead := runeCount(r.FormatLine(0, senders...))
	if budget < overhead {
		return "", false
	}
	textBudget := min(budget-overhead, recordTextChars)
	if textBudget == 0 {
		return "", false
	}
	return r.FormatLine(textBudget, senders...), true
}

// SnapshotFromAnchorRecords is the snapshot of anchor records: their lines joined by newlines, the source of every
// anchor that got a line, and the largest message id among them. The anchors share MaxSerializedChars equally, each
// one getting what the earlier lines left over.
func SnapshotFromAnchorRecords(anchors []*Record) (snapshot string, sources []SourceRef, maxMessageID int64) {
	remaining := MaxSerializedChars
	var lines, senders []string
	for _, record := range anchors {
		senders = append(senders, InboundSenders([]Record{*record})...)
	}
	for index, record := range anchors {
		quota := remaining / (len(anchors) - index)
		line, ok := record.BoundedLine(max(quota-1, 0), senders...)
		if !ok {
			continue
		}
		remaining = max(remaining-(runeCount(line)+1), 0)
		maxMessageID = max(maxMessageID, record.MessageID)
		lines = append(lines, line)
		sources = append(sources, record.SourceRef())
	}
	return strings.Join(lines, "\n"), sources, maxMessageID
}

// sanitizeSnapshot removes the angle brackets of a stored snapshot and keeps its line breaks.
func sanitizeSnapshot(snapshot string) string {
	lines := strings.Split(snapshot, "\n")
	for index, line := range lines {
		lines[index] = sanitizeUntrustedField(line)
	}
	return strings.Join(lines, "\n")
}

// SameTopic reports whether the record belongs to the chat and topic the advice came from.
func (batch AdviceBatch) SameTopic(record Record) bool {
	return record.ChatID == batch.SourceChatID && record.ThreadKey() == batch.SourceThreadKey
}

// RecordTriggers reports whether the record triggers a re-evaluation: same topic, message id above the watermark, and
// either an outbound or, with inboundTriggers, an analyzable inbound. An advice without watermark has no trigger.
func (batch AdviceBatch) RecordTriggers(record Record, inboundTriggers bool) bool {
	if batch.ReevalWatermark == nil || !batch.SameTopic(record) || record.MessageID <= *batch.ReevalWatermark {
		return false
	}
	if record.Direction == Out {
		return true
	}
	return inboundTriggers && record.Analyzable()
}

// TriggeringRecords are the records that trigger a re-evaluation, in their order; they point into records.
func (batch AdviceBatch) TriggeringRecords(records []Record, inboundTriggers bool) []*Record {
	var triggering []*Record
	for index := range records {
		if batch.RecordTriggers(records[index], inboundTriggers) {
			triggering = append(triggering, &records[index])
		}
	}
	return triggering
}

// TriggeringInboundRefs are the sources of the inbound records among the triggering records.
func (batch AdviceBatch) TriggeringInboundRefs(records []Record, inboundTriggers bool) []SourceRef {
	var refs []SourceRef
	for _, record := range batch.TriggeringRecords(records, inboundTriggers) {
		if record.Direction == In {
			refs = append(refs, record.SourceRef())
		}
	}
	return refs
}

// ReevalAttemptDue reports whether a re-evaluation may start at now: attempts left, and either no reservation or one
// that has expired.
func (batch AdviceBatch) ReevalAttemptDue(now time.Time) bool {
	if batch.ReevalAttempts >= MaxAttempts {
		return false
	}
	return batch.ReevalReservationExpired(now) || batch.ReevalNextAttemptAt == nil
}

// ReevalReservationExpired reports whether the reservation time is reached at now, compared to the second. An advice
// without reservation is not expired.
func (batch AdviceBatch) ReevalReservationExpired(now time.Time) bool {
	if batch.ReevalNextAttemptAt == nil {
		return false
	}
	return !batch.ReevalNextAttemptAt.Truncate(time.Second).After(now.Truncate(time.Second))
}

// snapshotLine is one line of a stored snapshot; anchor marks an inbound line.
type snapshotLine struct {
	text   string
	anchor bool
}

// SnapshotLineDirection is the direction a snapshot line states structurally. Only the first
// "(ID: n, inbound|outbound): " within 128 runes after "] from " counts, an inbound one also followed by an address mark;
// the sender name and the text are not read.
func SnapshotLineDirection(line string) (Direction, bool) {
	_, direction, ok := snapshotLineHead(line)
	return direction, ok
}

// snapshotLineHead is the message id and direction SnapshotLineDirection reads.
func snapshotLineHead(line string) (int64, Direction, bool) {
	if !strings.HasPrefix(line, "[") {
		return 0, "", false
	}
	const marker = "] from "
	start := strings.Index(line, marker)
	if start < 0 {
		return 0, "", false
	}
	rest := []rune(line[start+len(marker):])
	needle := []rune(" (ID: ")
	for index := 0; index <= senderChars && index+len(needle) <= len(rest); index++ {
		if !slices.Equal(rest[index:index+len(needle)], needle) {
			continue
		}
		cursor := index + len(needle)
		digitsStart := cursor
		for cursor < len(rest) && rest[cursor] >= '0' && rest[cursor] <= '9' {
			cursor++
		}
		if cursor == digitsStart {
			continue
		}
		id, err := strconv.ParseInt(string(rest[digitsStart:cursor]), 10, 64)
		if err != nil {
			continue
		}
		tail := string(rest[cursor:])
		switch {
		case strings.HasPrefix(tail, ", inbound): "), strings.HasPrefix(tail, ", inbound)（"):
			return id, In, true
		case strings.HasPrefix(tail, ", outbound): "):
			return id, Out, true
		}
	}
	return 0, "", false
}

// SnapshotLineIsInboundAnchor reports whether a snapshot line is structurally an inbound line.
func SnapshotLineIsInboundAnchor(line string) bool {
	direction, ok := SnapshotLineDirection(line)
	return ok && direction == In
}

// tailChars is the last maxChars runes of text.
func tailChars(text string, maxChars int) string {
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}
	return string(runes[len(runes)-maxChars:])
}

// assembleReevalInput lays out the re-evaluation input; truncated puts "[TRUNCATED]" before the snapshot lines.
func assembleReevalInput(result string, lines []snapshotLine, truncated bool, triggering string, others []string) string {
	var snapshot strings.Builder
	if truncated {
		snapshot.WriteString("[TRUNCATED]\n")
	}
	for _, line := range lines {
		snapshot.WriteString(line.text)
		snapshot.WriteByte('\n')
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Stored result:\n%s\n\nStored snapshot:\n%s\nTriggering owner replies:\n%sOther newer records:\n", result, snapshot.String(), triggering)
	for _, line := range others {
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.String()
}

// BuildReevalInput is the input of a single-suggestion re-evaluation, at most MaxSerializedChars runes: the stored
// result, the stored snapshot, the triggering records and the other records newer than the watermark in the topic.
// The stored result and every triggering record stay whole; with inboundTriggers an inbound with text above the
// watermark is a triggering record too. When the input is too long the oldest other records go first, then the oldest
// non-anchor snapshot lines; if inbound anchor lines still do not fit they are cut from the front and the snapshot
// starts with "[TRUNCATED]".
func (batch AdviceBatch) BuildReevalInput(records []Record, inboundTriggers bool) string {
	var snapshotMax int64
	if batch.ReevalWatermark != nil {
		snapshotMax = *batch.ReevalWatermark
	}
	var newer []*Record
	for index := range records {
		if batch.SameTopic(records[index]) && records[index].MessageID > snapshotMax {
			newer = append(newer, &records[index])
		}
	}
	slices.SortStableFunc(newer, compareRecords)
	var triggering strings.Builder
	var others []string
	senders := InboundSenders(slices.DeleteFunc(slices.Clone(records), func(record Record) bool { return record.ChatID != batch.SourceChatID }))
	for _, record := range newer {
		line := record.FormatLine(recordTextChars, senders...)
		if batch.RecordTriggers(*record, inboundTriggers) {
			triggering.WriteString(line)
			triggering.WriteByte('\n')
		} else {
			others = append(others, line)
		}
	}

	var lines []snapshotLine
	for line := range strings.SplitSeq(sanitizeSnapshot(batch.InputSnapshot), "\n") {
		if line != "" {
			lines = append(lines, snapshotLine{text: line, anchor: SnapshotLineIsInboundAnchor(line)})
		}
	}
	result := ""
	if batch.ResultJSON != nil {
		result = sanitizeUntrustedField(*batch.ResultJSON)
	}
	triggeringText := triggering.String()
	tooLong := func(lines []snapshotLine, truncated bool) bool {
		return runeCount(assembleReevalInput(result, lines, truncated, triggeringText, others)) > MaxSerializedChars
	}

	for tooLong(lines, false) && len(others) > 0 {
		others = others[1:]
	}
	for tooLong(lines, false) {
		index := slices.IndexFunc(lines, func(line snapshotLine) bool { return !line.anchor })
		if index < 0 {
			break
		}
		lines = slices.Delete(lines, index, index+1)
	}
	truncated := false
	if tooLong(lines, false) {
		truncated = true
		var anchors []string
		var withoutAnchors []snapshotLine
		for _, line := range lines {
			if line.anchor {
				anchors = append(anchors, line.text)
			} else {
				withoutAnchors = append(withoutAnchors, line)
			}
		}
		base := runeCount(assembleReevalInput(result, withoutAnchors, true, triggeringText, others))
		if base > MaxSerializedChars {
			lines = withoutAnchors
			truncated = false
		} else {
			kept := tailChars(strings.Join(anchors, "\n"), max(MaxSerializedChars-base-1, 0))
			lines = withoutAnchors
			if kept != "" {
				lines = slices.Insert(lines, 0, snapshotLine{text: kept, anchor: true})
			}
		}
	}
	return assembleReevalInput(result, lines, truncated, triggeringText, others)
}
