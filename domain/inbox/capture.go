package inbox

import (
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
// incoming group message must mention or reply to the operator. The display label of a whitelist entry does not matter.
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
	if message.IsGroup && !message.Outgoing && !message.MentionsOperator && !message.RepliesToOperator {
		return Record{}, false
	}
	return record, true
}
