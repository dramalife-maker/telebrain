package chat

import "fmt"

// TopicsStatus is whether task topics can be opened in the home chat.
type TopicsStatus int

// Statuses of ClassifyGroup.
const (
	// TopicsUnavailable is a chat that cannot open task topics: a group without Topics, or a private chat without topics mode.
	TopicsUnavailable TopicsStatus = iota
	// TopicsReady is a forum the bot can manage topics in.
	TopicsReady
	// PrivateTopicsReady is a private chat with the bot in topics mode.
	PrivateTopicsReady
)

// GroupFacts is what the startup preflight learns about the home chat.
type GroupFacts struct {
	IsForum bool
	// IsPrivate is a private chat with the bot.
	IsPrivate bool
	// BotTopicsEnabled is the topics mode of the bot account.
	BotTopicsEnabled bool
	// IsAdministrator and CanManageTopics are the standing of the bot in the chat; the owner counts as both.
	IsAdministrator bool
	CanManageTopics bool
}

// ClassifyGroup says what the home chat chatID allows. A forum the bot cannot manage topics in is an error that names
// what is missing; every other chat is a status and never an error.
func ClassifyGroup(chatID int64, facts GroupFacts) (TopicsStatus, error) {
	switch {
	case facts.IsForum && !facts.IsAdministrator:
		return TopicsUnavailable, fmt.Errorf("bot 在群組 %d 裡不是管理員。把它設成管理員並勾選「管理話題」。", chatID)
	case facts.IsForum && !facts.CanManageTopics:
		return TopicsUnavailable, fmt.Errorf("bot 在群組 %d 裡沒有「管理話題（Manage Topics）」權限，開不了任務 topic。到群組設定 → 管理員 → 選擇 bot → 打開那個開關。", chatID)
	case facts.IsForum:
		return TopicsReady, nil
	case facts.IsPrivate && facts.BotTopicsEnabled:
		return PrivateTopicsReady, nil
	default:
		return TopicsUnavailable, nil
	}
}
