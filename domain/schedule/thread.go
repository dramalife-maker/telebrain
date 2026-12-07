package schedule

import "context"

// ResolveThread is the topic a schedule or followup is delivered to: one that targets the home group without a topic
// (nil or 0) goes to the home thread when one is set (greater than 0); any other keeps its own.
func ResolveThread(chatID int64, threadID *int64, groupID int64, homeThread *int64) *int64 {
	if threadID != nil && *threadID != 0 {
		return threadID
	}
	if groupID == 0 || chatID != groupID || homeThread == nil || *homeThread <= 0 {
		return threadID
	}
	home := *homeThread
	return &home
}

// ThreadResolver applies ResolveThread with the settings stored at the time of the call.
type ThreadResolver interface {
	// Resolve is the topic of chatID to deliver to; settings that cannot be read leave threadID as it is.
	Resolve(ctx context.Context, chatID int64, threadID *int64) *int64
}

// NormalizeThread is the thread a schedule is stored with: 0 is no thread.
func NormalizeThread(threadID *int64) *int64 {
	if threadID != nil && *threadID == 0 {
		return nil
	}
	return threadID
}
