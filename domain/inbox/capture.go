package inbox

import (
	"strings"

	settingsdomain "telebrain/domain/settings"
	"telebrain/domain/userclient"
)

// listed reports whether chatID is on the whitelist.
func listed(entries []settingsdomain.InboxWhitelistEntry, chatID int64) bool {
	for _, entry := range entries {
		if entry.ChatID == chatID {
			return true
		}
	}
	return false
}

// ShouldCapture maps an observed message to the record to store, or reports that it is not captured: the chat must be on
// the whitelist of its kind (direct chats and groups have separate lists, an empty list listens to nothing), and an
// incoming group message must mention or reply to the operator, or hold one of the owner aliases. The display label of
// a whitelist entry does not matter. The record of an incoming message says how it is addressed to the operator.
func ShouldCapture(config settingsdomain.InboxConfig, message userclient.Observed) (Record, bool) {
	record, ok := FromObserved(message)
	if !ok {
		return Record{}, false
	}
	whitelist := config.DMWhitelist
	if message.IsGroup {
		whitelist = config.GroupWhitelist
	}
	if !listed(whitelist, message.ChatID) {
		return Record{}, false
	}
	if !message.Outgoing {
		record.ToOwner = addressed(config.OwnerAliases, message, record.Text)
	}
	if message.IsGroup && !message.Outgoing && record.ToOwner == nil {
		return Record{}, false
	}
	return record, true
}

// addressed is how an incoming message is addressed to the operator, nil when it is not; an alias matches in any letter
// case, the first of the list wins.
func addressed(aliases []string, message userclient.Observed, text *string) *ToOwner {
	switch {
	case message.MentionsOperator:
		return &ToOwner{Kind: AddressedByMention}
	case message.RepliesToOperator:
		return &ToOwner{Kind: AddressedByReply}
	case text == nil:
		return nil
	}
	lower := strings.ToLower(*text)
	for _, alias := range aliases {
		if alias != "" && strings.Contains(lower, strings.ToLower(alias)) {
			return &ToOwner{Kind: AddressedByAlias, Alias: alias}
		}
	}
	return nil
}
