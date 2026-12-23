package schedule

import (
	"context"
	"strconv"
)

// The default schedule that delivers the owner's interest feed once a day.
const (
	// InterestFeedTitle is the title of the default interest feed schedule.
	InterestFeedTitle = "興趣動態"
	// InterestFeedCron runs it every day at 08:30 Taiwan time.
	InterestFeedCron = "30 8 * * *"
	// interestTopicsMin and interestTopicsMax are how many topics a run looks up.
	interestTopicsMin = 3
	interestTopicsMax = 5
)

// InterestFeedPrompt is what the agent is asked on each run.
var InterestFeedPrompt = "為我整理今天的興趣動態。\n" +
	"1. 先用 memory_list／memory_search 了解我的興趣、專案與標籤。\n" +
	"2. 挑 " + strconv.Itoa(interestTopicsMin) + " 到 " + strconv.Itoa(interestTopicsMax) + " 個主題，各用網路搜尋找 1 則最近 24 小時內真正重要的更新。\n" +
	"3. 每則一行重點，附來源連結；依主題分組。\n" +
	"語氣清楚直接、讓人一眼能掃完；不誇大、不用聳動或標題黨的字眼；不確定的不要寫。\n" +
	"沒有值得看的，就只回「今天沒有值得看的動態」。"

// SeedFlag remembers that the default interest feed was created; once it is set the schedule is never created again,
// whatever became of it.
type SeedFlag interface {
	// Seeded reports whether the interest feed schedule was created.
	Seeded(ctx context.Context) (bool, error)
	// MarkSeeded records that it was created.
	MarkSeeded(ctx context.Context) error
}

// InterestFeedInput is the default interest feed: an agent schedule on the given agent that sends to the chat and
// thread of the home conversation.
func InterestFeedInput(chatID int64, threadID *int64, agentType string) NewInput {
	input := NewInput{
		Title: InterestFeedTitle, Kind: KindAgent, Prompt: InterestFeedPrompt, Cron: InterestFeedCron, IsRecurring: true,
		Sphere: "personal", ChatID: strconv.FormatInt(chatID, 10), AgentType: &agentType,
	}
	if threadID != nil {
		thread := strconv.FormatInt(*threadID, 10)
		input.ThreadID = &thread
	}
	return input
}
