package inbox

import (
	"slices"
	"time"
)

// Limits of the lead-ins of a message addressed to the owner.
const (
	// LeadInWindow is how long before an addressed message the same sender's unaddressed messages count as its lead-in.
	LeadInWindow = 10 * time.Minute
	// MaxLeadIns is the most messages of the same sender one addressed message takes in, the latest first.
	MaxLeadIns = 5
)

// sameSender reports whether two records are from the same person: by Telegram user id when both have one, else by
// the sender name.
func sameSender(left, right Record) bool {
	if left.FromID != 0 && right.FromID != 0 {
		return left.FromID == right.FromID
	}
	return left.From != nil && right.From != nil && *left.From == *right.From
}

// WithLeadIns returns a copy of records in which the unaddressed group messages that an addressed group message takes
// in carry ToOwner of kind AddressedByLeadIn: the message it replies to, and the latest MaxLeadIns messages of the same
// sender in the same chat/topic within LeadInWindow before it. The mark lives in memory only.
func WithLeadIns(records []Record) []Record {
	marked := slices.Clone(records)
	for _, addressed := range records {
		if addressed.Direction != In || !addressed.Group || addressed.ToOwner == nil || addressed.ToOwner.Kind == AddressedByLeadIn {
			continue
		}
		at, parsed := parseRecordDate(addressed.Date)
		var candidates []int
		for index, record := range marked {
			if !record.Unaddressed() || record.ChatID != addressed.ChatID {
				continue
			}
			if addressed.ReplyTo != nil && record.MessageID == *addressed.ReplyTo {
				marked[index].ToOwner = &ToOwner{Kind: AddressedByLeadIn}
				continue
			}
			if !parsed || record.ThreadKey() != addressed.ThreadKey() || record.MessageID >= addressed.MessageID || !sameSender(record, addressed) {
				continue
			}
			if when, ok := parseRecordDate(record.Date); ok && !when.After(at) && at.Sub(when) <= LeadInWindow {
				candidates = append(candidates, index)
			}
		}
		slices.SortFunc(candidates, func(left, right int) int { return compareRecords(&marked[right], &marked[left]) })
		for _, index := range candidates[:min(len(candidates), MaxLeadIns)] {
			marked[index].ToOwner = &ToOwner{Kind: AddressedByLeadIn}
		}
	}
	return marked
}

// parseRecordDate reads the RFC 3339 date of a record.
func parseRecordDate(date string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339, date)
	return at, err == nil
}
