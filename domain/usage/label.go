package usage

import (
	"strconv"

	agentdomain "telebrain/domain/agent"
)

// otherLabel is the label of RunUnknown and of a kind without a label.
const otherLabel = "其他"

// kindLabels is the name the console shows for each run kind; every agentdomain.RunKinds entry has one.
var kindLabels = map[agentdomain.RunKind]string{
	agentdomain.RunChat:             "主對話",
	agentdomain.RunSessionOpen:      "開新對話",
	agentdomain.RunSessionSummary:   "對話摘要",
	agentdomain.RunHeartbeat:        "心跳",
	agentdomain.RunSchedule:         "排程",
	agentdomain.RunScheduleDraft:    "排程草稿",
	agentdomain.RunFollowupPoll:     "跟進輪詢",
	agentdomain.RunFollowupResult:   "跟進結果",
	agentdomain.RunDigestClassify:   "收件匣摘要分類",
	agentdomain.RunDigestSummary:    "收件匣內容摘要",
	agentdomain.RunAdviceScreen:     "建議初篩",
	agentdomain.RunAdviceAnalysis:   "建議分析",
	agentdomain.RunAdviceReeval:     "建議重新評估",
	agentdomain.RunAdviceDiscussion: "建議討論",
	agentdomain.RunHabitLearning:    "習慣學習",
	agentdomain.RunMemoryNotice:     "記憶提醒",
	agentdomain.RunCoworker:         "同事群組",
	agentdomain.RunTodosyncSuggest:  "待辦同步建議",
	agentdomain.RunStudioWindow:     "工作室 PM",
	agentdomain.RunStudioWorker:     "工作室 worker",
	agentdomain.RunStudioResult:     "工作室回報",
	agentdomain.RunUnknown:          otherLabel,
}

// KindLabel is the name the console shows for kind; 其他 for an unknown code.
func KindLabel(kind string) string {
	if label, found := kindLabels[agentdomain.RunKind(kind)]; found {
		return label
	}
	return otherLabel
}

// ScheduleLabel is the name the console shows for the turns of agent schedule id titled title.
func ScheduleLabel(id int64, title string) string {
	label := "排程 S-" + strconv.FormatInt(id, 10)
	if title == "" {
		return label
	}
	return label + "（" + title + "）"
}
