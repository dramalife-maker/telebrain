package selfupdate

// Running is the work in progress that a restart would cut off.
type Running struct {
	// Conversation is a turn of the main chat or a topic, Advice a discussion of an advice, Sync an external todo
	// sync, Schedule an agent schedule and Followup a followup.
	Conversation, Advice, Sync, Schedule, Followup bool
}

// Name is the first running kind as the operator is told, blank when nothing runs.
func (running Running) Name() string {
	switch {
	case running.Conversation:
		return "對話"
	case running.Advice:
		return "建議討論"
	case running.Sync:
		return "外部同步"
	case running.Schedule:
		return "排程"
	case running.Followup:
		return "追蹤事項"
	}
	return ""
}
