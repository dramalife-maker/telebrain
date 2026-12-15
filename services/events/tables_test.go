package events_test

import (
	"slices"
	"sync"
	"testing"

	"telebrain/domain/event"
	"telebrain/services/events"
)

// recordingPublisher keeps the topics published to it.
type recordingPublisher struct {
	mutex  sync.Mutex
	topics []event.Topic
}

func (recorded *recordingPublisher) Publish(topic event.Topic) {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	recorded.topics = append(recorded.topics, topic)
}

// take returns the sorted topics published since the last take.
func (recorded *recordingPublisher) take() []event.Topic {
	recorded.mutex.Lock()
	defer recorded.mutex.Unlock()
	taken := slices.Clone(recorded.topics)
	recorded.topics = nil
	slices.Sort(taken)
	return taken
}

// Feature: 控制台即時事件
//
//	Scenario: 資料表對應主題（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given console-live-events 規格列的收件匣、建議討論、設定資料表
//	  When 查某張表或一組表被寫入要發的主題
//	  Then 收件匣三張表發 inbox，討論訊息發 advice-thread，建議批次兩個都發，設定的各張表發 settings；其他表不發；多張表合併後主題不重複
func Test_TopicsOfTables_MapsEachTable(t *testing.T) {
	testCases := []struct {
		name   string
		tables []string
		want   []event.Topic
	}{
		{"candidates", []string{"inbox_candidates"}, []event.Topic{event.TopicInbox}},
		{"batches publish both", []string{"inbox_advice_batches"}, []event.Topic{event.TopicAdviceThread, event.TopicInbox}},
		{"inputs", []string{"inbox_advice_inputs"}, []event.Topic{event.TopicInbox}},
		{"links of advice and todos", []string{"inbox_advice_todos"}, []event.Topic{event.TopicInbox, event.TopicTodos}},
		{"messages", []string{"inbox_advice_messages"}, []event.Topic{event.TopicAdviceThread}},
		{"outbound sends", []string{"inbox_advice_outbound"}, []event.Topic{event.TopicAdviceThread}},
		{"app_settings", []string{"app_settings"}, []event.Topic{event.TopicSettings}},
		{"agents", []string{"agents"}, []event.Topic{event.TopicSettings}},
		{"providers", []string{"providers"}, []event.Topic{event.TopicSettings}},
		{"agent_models", []string{"agent_models"}, []event.Topic{event.TopicSettings}},
		{"chat_allowed", []string{"chat_allowed"}, []event.Topic{event.TopicSettings}},
		{"inbox_whitelist", []string{"inbox_whitelist"}, []event.Topic{event.TopicSettings}},
		{"advice sessions are silent", []string{"inbox_advice_sessions"}, nil},
		{"audit log is silent", []string{"audit_log"}, nil},
		{"unrelated tables are silent", []string{"todos", "sessions"}, nil},
		{"merged without duplicates", []string{"inbox_advice_batches", "inbox_advice_inputs", "inbox_advice_messages", "app_settings"},
			[]event.Topic{event.TopicAdviceThread, event.TopicInbox, event.TopicSettings}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := events.TopicsOfTables(testCase.tables); !slices.Equal(got, testCase.want) {
				t.Fatalf("TopicsOfTables(%v) = %v, want %v", testCase.tables, got, testCase.want)
			}
		})
	}
}

// Feature: 控制台即時事件
//
//	Scenario: 寫入觀察者依表發布主題（go-live-events-missing-topics: Every console topic has a publisher）
//	  Given 一個記錄用的發布者與 PublishTableChanges
//	  When 觀察者收到 [agents, inbox_advice_batches] 與 [audit_log]
//	  Then 發布 settings、advice-thread、inbox 各一次；第二次呼叫沒有發布
func Test_PublishTableChanges_PublishesTopicsOfTables(t *testing.T) {
	recorded := &recordingPublisher{}
	observe := events.PublishTableChanges(recorded)

	observe([]string{"agents", "inbox_advice_batches"})
	got := recorded.take()
	observe([]string{"audit_log"})
	silent := recorded.take()

	if want := []event.Topic{event.TopicAdviceThread, event.TopicInbox, event.TopicSettings}; !slices.Equal(got, want) {
		t.Fatalf("published %v, want %v", got, want)
	}
	if len(silent) != 0 {
		t.Fatalf("audit_log published %v", silent)
	}
}
