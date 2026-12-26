package query

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"telebrain/domain/chat"
	"telebrain/domain/hometopic"
	"telebrain/domain/session"
	settingsdomain "telebrain/domain/settings"
)

// ListHomeTopics lists the topics of the home group telebrain knows of.
type ListHomeTopics struct {
	settings settingsdomain.Repository
	record   *chat.TopicRecord
	sessions session.Repository
	made     hometopic.Repository
}

// NewListHomeTopics creates the query.
func NewListHomeTopics(settings settingsdomain.Repository, record *chat.TopicRecord, sessions session.Repository, made hometopic.Repository) *ListHomeTopics {
	return &ListHomeTopics{settings: settings, record: record, sessions: sessions, made: made}
}

// Handle returns the recorded topics of chat.group_id, most recently seen first, then the topics of that chat that have
// a session record and were not recorded; those have no Name and a zero LastSeenAt. The topics telebrain made in the chat,
// former ones too, are left out. Empty while no home group is stored.
func (query *ListHomeTopics) Handle(ctx context.Context) ([]chat.SeenTopic, error) {
	stored, err := query.settings.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if stored.State != settingsdomain.LoadStateLoaded || stored.Config.Chat.GroupID == 0 {
		return nil, nil
	}
	group := stored.Config.Chat.GroupID
	made, err := query.made.List(ctx, group)
	if err != nil {
		return nil, err
	}
	isMade := make(map[string]bool, len(made))
	for _, topic := range made {
		if topic.ThreadID != 0 {
			isMade[strconv.FormatInt(topic.ThreadID, 10)] = true
		}
	}
	topics := slices.DeleteFunc(query.record.Topics(group), func(topic chat.SeenTopic) bool { return isMade[topicName(topic.ThreadID)] })
	listings, err := query.sessions.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	known := make(map[string]bool, len(topics))
	for _, topic := range topics {
		known[topicName(topic.ThreadID)] = true
	}
	groupID := strconv.FormatInt(group, 10)
	for _, listing := range listings {
		if listing.ChatID != groupID || known[topicName(listing.ThreadID)] || isMade[topicName(listing.ThreadID)] {
			continue
		}
		known[topicName(listing.ThreadID)] = true
		topics = append(topics, chat.SeenTopic{ThreadID: listing.ThreadID})
	}
	return topics, nil
}

// topicName is the comparison key of a thread id; General is blank.
func topicName(threadID *string) string {
	if threadID == nil {
		return ""
	}
	return *threadID
}
