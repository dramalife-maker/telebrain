package chat

import (
	"sync"
	"time"
)

// maxSeenTopics is the most topics a TopicRecord keeps.
const maxSeenTopics = 50

// SeenTopic is a topic a message was received in.
type SeenTopic struct {
	// ThreadID is the internal thread id; nil is General.
	ThreadID *string
	// Name is nil while no message told the name of the topic.
	Name       *string
	LastSeenAt time.Time
}

type topicKey struct {
	chatID    int64
	threadID  string
	hasThread bool
}

type topicEntry struct {
	key    topicKey
	name   string
	seenAt time.Time
}

// TopicRecord keeps, in memory only, the topics messages were received in: at most maxSeenTopics, the least recently
// seen dropped first. It holds no message text and no sender. Safe for concurrent use.
type TopicRecord struct {
	now func() time.Time

	mutex sync.Mutex
	// entries are ordered most recently seen first.
	entries []topicEntry
}

// NewTopicRecord creates an empty record; now is time.Now when nil.
func NewTopicRecord(now func() time.Time) *TopicRecord {
	if now == nil {
		now = time.Now
	}
	return &TopicRecord{now: now}
}

// Record notes a message in a topic of a chat; a blank name keeps the name already known.
func (record *TopicRecord) Record(chatID int64, threadID *string, name string) {
	key := topicKey{chatID: chatID}
	if threadID != nil {
		key.threadID, key.hasThread = *threadID, true
	}
	record.mutex.Lock()
	defer record.mutex.Unlock()
	entry := topicEntry{key: key, name: name, seenAt: record.now()}
	for index, known := range record.entries {
		if known.key == key {
			if entry.name == "" {
				entry.name = known.name
			}
			record.entries = append(record.entries[:index], record.entries[index+1:]...)
			break
		}
	}
	record.entries = append([]topicEntry{entry}, record.entries...)
	if len(record.entries) > maxSeenTopics {
		record.entries = record.entries[:maxSeenTopics]
	}
}

// Topics are the recorded topics of a chat, most recently seen first.
func (record *TopicRecord) Topics(chatID int64) []SeenTopic {
	record.mutex.Lock()
	defer record.mutex.Unlock()
	var topics []SeenTopic
	for _, entry := range record.entries {
		if entry.key.chatID != chatID {
			continue
		}
		topic := SeenTopic{LastSeenAt: entry.seenAt}
		if entry.key.hasThread {
			threadID := entry.key.threadID
			topic.ThreadID = &threadID
		}
		if entry.name != "" {
			name := entry.name
			topic.Name = &name
		}
		topics = append(topics, topic)
	}
	return topics
}
