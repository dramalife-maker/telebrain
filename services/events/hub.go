// Package events broadcasts change topics to the console's event streams.
package events

import (
	"sync"
	"time"

	"telebrain/domain/event"
)

const (
	// DefaultCoalesceWindow is how long a topic collects repeated changes before it is sent once.
	DefaultCoalesceWindow = 200 * time.Millisecond
	// MaxSubscribers is the number of event streams that can be open at once.
	MaxSubscribers = 16
	// SubscriberBuffer is how many events a subscriber may fall behind before it must resync.
	SubscriberBuffer = 64
)

// Options configures a Hub.
type Options struct {
	// CoalesceWindow defaults to DefaultCoalesceWindow.
	CoalesceWindow time.Duration
}

// Subscription receives the topics broadcast by a Hub.
type Subscription struct {
	topics chan event.Topic
	lagged chan struct{}
}

// Topics delivers each broadcast topic.
func (subscription *Subscription) Topics() <-chan event.Topic { return subscription.topics }

// Lagged signals that the subscriber missed topics and must refresh everything.
func (subscription *Subscription) Lagged() <-chan struct{} { return subscription.lagged }

// Hub merges topic changes published within a window into one event per topic and fans them out.
type Hub struct {
	window time.Duration

	mutex       sync.Mutex
	pending     map[event.Topic]bool
	subscribers map[*Subscription]struct{}
	isClosed    bool

	wake chan struct{}
	stop chan struct{}
	done chan struct{}
}

var _ event.Publisher = (*Hub)(nil)

// NewHub starts a hub; call Close to stop its goroutine.
func NewHub(options Options) *Hub {
	window := options.CoalesceWindow
	if window <= 0 {
		window = DefaultCoalesceWindow
	}
	hub := &Hub{
		window:      window,
		pending:     map[event.Topic]bool{},
		subscribers: map[*Subscription]struct{}{},
		wake:        make(chan struct{}, 1),
		stop:        make(chan struct{}),
		done:        make(chan struct{}),
	}
	go hub.run()
	return hub
}

// Publish marks topic as changed; subscribers receive one event per topic per window.
func (hub *Hub) Publish(topic event.Topic) {
	hub.mutex.Lock()
	if hub.isClosed {
		hub.mutex.Unlock()
		return
	}
	hub.pending[topic] = true
	hub.mutex.Unlock()

	select {
	case hub.wake <- struct{}{}:
	default:
	}
}

// Subscribe registers a subscriber; it is refused when MaxSubscribers streams are open or the hub is closed.
func (hub *Hub) Subscribe() (*Subscription, bool) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	if hub.isClosed || len(hub.subscribers) >= MaxSubscribers {
		return nil, false
	}
	subscription := &Subscription{
		topics: make(chan event.Topic, SubscriberBuffer),
		lagged: make(chan struct{}, 1),
	}
	hub.subscribers[subscription] = struct{}{}
	return subscription, true
}

// HasSubscribers reports whether at least one event stream is open.
func (hub *Hub) HasSubscribers() bool {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	return len(hub.subscribers) > 0
}

// Unsubscribe removes a subscriber; it is safe to call more than once.
func (hub *Hub) Unsubscribe(subscription *Subscription) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	delete(hub.subscribers, subscription)
}

// Close stops the hub and waits for its goroutine; later publishes and subscriptions are ignored.
func (hub *Hub) Close() {
	hub.mutex.Lock()
	if hub.isClosed {
		hub.mutex.Unlock()
		return
	}
	hub.isClosed = true
	hub.mutex.Unlock()
	close(hub.stop)
	<-hub.done
}

// run waits for a publish, lets the window pass, then broadcasts every pending topic once.
func (hub *Hub) run() {
	defer close(hub.done)
	for {
		select {
		case <-hub.stop:
			return
		case <-hub.wake:
		}
		select {
		case <-hub.stop:
			return
		case <-time.After(hub.window):
		}
		hub.flush()
	}
}

func (hub *Hub) flush() {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	topics := make([]event.Topic, 0, len(hub.pending))
	for topic := range hub.pending {
		topics = append(topics, topic)
	}
	clear(hub.pending)
	for subscription := range hub.subscribers {
		for _, topic := range topics {
			select {
			case subscription.topics <- topic:
			default:
				select {
				case subscription.lagged <- struct{}{}:
				default:
				}
			}
		}
	}
}
