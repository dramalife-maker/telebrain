// Package event names the change topics the console subscribes to and the port that publishes them.
package event

// Topic names a kind of data that changed.
type Topic string

// Topics a subscriber can receive.
const (
	TopicTodos        Topic = "todos"
	TopicTodoSync     Topic = "todo-sync"
	TopicSchedules    Topic = "schedules"
	TopicInbox        Topic = "inbox"
	TopicAdviceThread Topic = "advice-thread"
	TopicMemory       Topic = "memory"
	TopicProjects     Topic = "projects"
	TopicSessions     Topic = "sessions"
	TopicSettings     Topic = "settings"
	TopicStatus       Topic = "status"
	TopicBrain        Topic = "brain"
	TopicLogs         Topic = "logs"
	TopicOnboarding   Topic = "onboarding"
	TopicStudios      Topic = "studios"
)

// Publisher announces that data of a topic changed. Commands and the database write observer call it after the
// write is committed.
type Publisher interface {
	Publish(topic Topic)
}
