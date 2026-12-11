package brain

import (
	"strings"

	"telebrain/domain/relay"
)

const (
	reminderHeader = "[背景提醒紀錄｜以下是你稍早以心跳送給使用者的提醒，僅供上下文]"
	// maxReminders is how many reminders wait for the next message of the user, and maxReminderRunes how much of each.
	maxReminders     = 5
	maxReminderRunes = 1000
)

// noteReminder keeps a reminder the heartbeat sent, for the next message of the user in the main conversation. The notes
// are held in memory only.
func (brain *Brain) noteReminder(text string) {
	if runes := []rune(text); len(runes) > maxReminderRunes {
		text = string(runes[:maxReminderRunes])
	}
	brain.remindersMutex.Lock()
	defer brain.remindersMutex.Unlock()
	brain.reminders = append(brain.reminders, text)
	brain.reminders = brain.reminders[max(len(brain.reminders)-maxReminders, 0):]
}

// takeReminders is the block that goes before a message of the main conversation, empty when there is nothing to tell
// or the message is of another conversation; the notes it holds are forgotten.
func (brain *Brain) takeReminders(chatID string, threadID *string) string {
	homeChat, homeThread := brain.homeConversation()
	given, home := relay.NormalizeThreadID(threadID), relay.NormalizeThreadID(homeThread)
	if chatID != homeChat || (given == nil) != (home == nil) || (given != nil && *given != *home) {
		return ""
	}
	brain.remindersMutex.Lock()
	defer brain.remindersMutex.Unlock()
	if len(brain.reminders) == 0 {
		return ""
	}
	block := reminderHeader + "\n" + strings.Join(brain.reminders, "\n\n") + "\n---\n"
	brain.reminders = nil
	return block
}
