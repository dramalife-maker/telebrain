package events

import (
	"testing"
	"time"

	"telebrain/domain/event"
)

const testWindow = 40 * time.Millisecond

func newTestHub(t *testing.T) *Hub {
	t.Helper()
	hub := NewHub(Options{CoalesceWindow: testWindow})
	t.Cleanup(hub.Close)
	return hub
}

func subscribe(t *testing.T, hub *Hub) *Subscription {
	t.Helper()
	subscription, isAccepted := hub.Subscribe()
	if !isAccepted {
		t.Fatal("subscription was refused")
	}
	t.Cleanup(func() { hub.Unsubscribe(subscription) })
	return subscription
}

func receiveTopic(t *testing.T, subscription *Subscription) (event.Topic, bool) {
	t.Helper()
	select {
	case topic := <-subscription.Topics():
		return topic, true
	case <-time.After(10 * testWindow):
		return "", false
	}
}

// Feature: 事件中心
//
//	Scenario: 同一主題在視窗內的多次發布合併成一個事件（go-todos-mcp-events: Server-sent events parity）
//	  Given 一個訂閱者與 40 毫秒的合併視窗
//	  When 在視窗內對 todos 發布五次
//	  Then 訂閱者只收到一個 todos 事件
func Test_Hub_Publish_CoalescesBurst_SameTopic(t *testing.T) {
	hub := newTestHub(t)
	subscription := subscribe(t, hub)

	for range 5 {
		hub.Publish(event.TopicTodos)
	}

	if topic, isReceived := receiveTopic(t, subscription); !isReceived || topic != event.TopicTodos {
		t.Fatalf("first event = %q, %v", topic, isReceived)
	}
	if topic, isReceived := receiveTopic(t, subscription); isReceived {
		t.Fatalf("burst produced a second event %q", topic)
	}
}

// Feature: 事件中心
//
//	Scenario: 不同主題各送一次，視窗過後的新發布再送一次
//	  Given 一個訂閱者
//	  When 同一視窗內發布 todos 與 inbox，視窗過後再發布 todos
//	  Then 第一輪收到 todos 與 inbox 各一個，之後再收到一個 todos
func Test_Hub_Publish_DeliversEachTopicPerWindow(t *testing.T) {
	hub := newTestHub(t)
	subscription := subscribe(t, hub)

	hub.Publish(event.TopicTodos)
	hub.Publish(event.TopicInbox)
	first := map[event.Topic]bool{}
	for range 2 {
		topic, isReceived := receiveTopic(t, subscription)
		if !isReceived {
			t.Fatalf("missing event, got %v", first)
		}
		first[topic] = true
	}
	hub.Publish(event.TopicTodos)
	topic, isReceived := receiveTopic(t, subscription)

	if !first[event.TopicTodos] || !first[event.TopicInbox] || !isReceived || topic != event.TopicTodos {
		t.Fatalf("first=%v second=%q,%v", first, topic, isReceived)
	}
}

// Feature: 事件中心
//
//	Scenario: 訂閱上限 16 條（go-todos-mcp-events: Server-sent events parity）
//	  Given 已有 16 個訂閱者
//	  When 第 17 個訂閱，再有一個訂閱者退出後重試
//	  Then 第 17 個被拒絕，退出後被接受
func Test_Hub_Subscribe_RefusesBeyondLimit(t *testing.T) {
	hub := newTestHub(t)
	var subscriptions []*Subscription
	for range MaxSubscribers {
		subscriptions = append(subscriptions, subscribe(t, hub))
	}

	_, isAcceptedAtLimit := hub.Subscribe()
	hub.Unsubscribe(subscriptions[0])
	extra, isAcceptedAfterExit := hub.Subscribe()

	if isAcceptedAtLimit || !isAcceptedAfterExit {
		t.Fatalf("atLimit=%v afterExit=%v", isAcceptedAtLimit, isAcceptedAfterExit)
	}
	hub.Unsubscribe(extra)
}

// Feature: 事件中心
//
//	Scenario: 落後的訂閱者收到 resync 訊號（go-todos-mcp-events: Server-sent events parity）
//	  Given 一個不讀取的訂閱者
//	  When 連續發布超過緩衝容量的獨立事件
//	  Then 訂閱者的落後訊號被觸發
func Test_Hub_Publish_SignalsLag_SlowSubscriber(t *testing.T) {
	hub := NewHub(Options{CoalesceWindow: time.Millisecond})
	t.Cleanup(hub.Close)
	subscription := subscribe(t, hub)

	for range SubscriberBuffer + 20 {
		hub.Publish(event.TopicTodos)
		time.Sleep(3 * time.Millisecond)
	}

	select {
	case <-subscription.Lagged():
	case <-time.After(time.Second):
		t.Fatal("no lag signal")
	}
}

// Feature: 事件中心
//
//	Scenario: 關閉後發布不會出錯
//	  Given 已關閉的事件中心
//	  When 發布與訂閱
//	  Then 不 panic，且訂閱被拒絕
func Test_Hub_Close_IgnoresPublishAndRefusesSubscribe(t *testing.T) {
	hub := NewHub(Options{CoalesceWindow: testWindow})
	hub.Close()
	hub.Close()

	hub.Publish(event.TopicTodos)
	_, isAccepted := hub.Subscribe()

	if isAccepted {
		t.Fatal("closed hub accepted a subscription")
	}
}
