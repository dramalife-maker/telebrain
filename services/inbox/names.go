package inbox

import (
	"strconv"
	"strings"

	domain "telebrain/domain/inbox"
	"telebrain/domain/userclient"
)

// resolvedLabels are the names a digest run shows for a chat and its topic.
type resolvedLabels struct {
	chatTitle string
	// threadTitle is nil outside topics.
	threadTitle *string
}

type topicKey struct {
	chatID int64
	thread string
}

// nameCache keeps the names found so far: from captured rows, or resolved through the user client.
type nameCache struct {
	chats   map[int64]string
	threads map[topicKey]string
}

func usable(title *string) (string, bool) {
	if title == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(*title)
	return trimmed, trimmed != ""
}

// resolve fills the cache from the titles the records carry, asks titles once for each chat and topic that is still
// unnamed, and returns the labels of every chat and topic of the records; a name that cannot be found is the id.
func (cache *nameCache) resolve(records []domain.Record, titles Titles) map[threadKey]resolvedLabels {
	if cache.chats == nil {
		cache.chats, cache.threads = map[int64]string{}, map[topicKey]string{}
	}
	for _, record := range records {
		if title, ok := usable(record.ChatTitle); ok {
			if _, known := cache.chats[record.ChatID]; !known {
				cache.chats[record.ChatID] = title
			}
		}
		if record.ThreadID != nil {
			if title, ok := usable(record.ThreadTitle); ok {
				if _, known := cache.threads[topicKey{record.ChatID, *record.ThreadID}]; !known {
					cache.threads[topicKey{record.ChatID, *record.ThreadID}] = title
				}
			}
		}
	}
	asked := map[int64]bool{}
	askedTopics := map[topicKey]bool{}
	for _, record := range records {
		if _, known := cache.chats[record.ChatID]; !known && !asked[record.ChatID] {
			asked[record.ChatID] = true
			if title, found := titles.ChatTitle(record.ChatID); found && strings.TrimSpace(title) != "" {
				cache.chats[record.ChatID] = strings.TrimSpace(title)
			}
		}
		if record.ThreadID == nil {
			continue
		}
		key := topicKey{record.ChatID, *record.ThreadID}
		if _, known := cache.threads[key]; !known && !askedTopics[key] {
			askedTopics[key] = true
			if title, found := titles.ThreadTitle(record.ChatID, *record.ThreadID); found && strings.TrimSpace(title) != "" {
				cache.threads[key] = strings.TrimSpace(title)
			}
		}
	}
	labels := map[threadKey]resolvedLabels{}
	for _, record := range records {
		key := keyOf(record)
		chatTitle, known := cache.chats[record.ChatID]
		if !known {
			chatTitle = formatID(record.ChatID)
		}
		label := resolvedLabels{chatTitle: chatTitle}
		if record.ThreadID != nil {
			title, known := cache.threads[topicKey{record.ChatID, *record.ThreadID}]
			if !known {
				title = *record.ThreadID
			}
			label.threadTitle = &title
		}
		labels[key] = label
	}
	return labels
}

// HubTitles resolves chat titles from the recent dialogs of the user client, then from the titles of the messages it
// observed; topic titles are not available.
type HubTitles struct{ Hub *userclient.Hub }

// ChatTitle implements Titles.
func (titles HubTitles) ChatTitle(chatID int64) (string, bool) {
	for _, dialog := range titles.Hub.Dialogs() {
		if dialog.ChatID == chatID && dialog.Title != nil && strings.TrimSpace(*dialog.Title) != "" {
			return *dialog.Title, true
		}
	}
	if title, seen := titles.Hub.ChatTitle(chatID); seen && strings.TrimSpace(title) != "" {
		return title, true
	}
	return "", false
}

// ThreadTitle implements Titles.
func (HubTitles) ThreadTitle(int64, string) (string, bool) { return "", false }

func formatID(id int64) string { return strconv.FormatInt(id, 10) }
