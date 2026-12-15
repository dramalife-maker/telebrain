package events

import (
	"slices"

	"telebrain/domain/event"
)

// tableTopics maps a database table to the topics its committed writes publish. Only the tables of the
// inbox, advice discussion and settings topics are listed; the other topics are published by their commands, except
// that the links of advice and todos also publish todos: the sync of a todo with its advice writes the todo with them.
var tableTopics = map[string][]event.Topic{
	"inbox_candidates":      {event.TopicInbox},
	"inbox_advice_batches":  {event.TopicInbox, event.TopicAdviceThread},
	"inbox_advice_inputs":   {event.TopicInbox},
	"inbox_advice_todos":    {event.TopicInbox, event.TopicTodos},
	"inbox_advice_messages": {event.TopicAdviceThread},
	"inbox_advice_outbound": {event.TopicAdviceThread},
	"app_settings":          {event.TopicSettings},
	"agents":                {event.TopicSettings},
	"providers":             {event.TopicSettings},
	"agent_models":          {event.TopicSettings},
	"chat_allowed":          {event.TopicSettings},
	"inbox_whitelist":       {event.TopicSettings},
}

// TopicsOfTables returns the topics, sorted and without duplicates, that a write to the tables publishes;
// tables that publish nothing are ignored.
func TopicsOfTables(tables []string) []event.Topic {
	var topics []event.Topic
	for _, table := range tables {
		topics = append(topics, tableTopics[table]...)
	}
	slices.Sort(topics)
	return slices.Compact(topics)
}

// PublishTableChanges returns the observer that publishes the topics of every committed table write; it is
// the argument of rdbms.Observe.
func PublishTableChanges(publisher event.Publisher) func(tables []string) {
	return func(tables []string) {
		for _, topic := range TopicsOfTables(tables) {
			publisher.Publish(topic)
		}
	}
}
