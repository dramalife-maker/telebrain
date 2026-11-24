package inbox

import "context"

// ProcessedKey identifies a message that has been handled: the chat, the forum topic ("" outside topics) and the
// message id, the key of the candidate table.
type ProcessedKey struct {
	ChatID    int64
	ThreadKey string
	MessageID int64
}

// ProcessedSet holds the messages that have been captured or dismissed; their JSONL rows are pruned sooner.
type ProcessedSet map[ProcessedKey]struct{}

// Has reports whether the message of the record has been processed.
func (set ProcessedSet) Has(record Record) bool {
	key := ProcessedKey{ChatID: record.ChatID, MessageID: record.MessageID}
	if record.ThreadID != nil {
		key.ThreadKey = *record.ThreadID
	}
	_, found := set[key]
	return found
}

// ProcessedRepository reads which messages have been processed.
type ProcessedRepository interface {
	ListProcessed(ctx context.Context) (ProcessedSet, error)
}
