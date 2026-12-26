// Package hometopics splits the owner's private chat with the bot into topics: it makes the topics, sends each message
// to the topic of its kind, replaces a topic that cannot be written and falls back to the chat without a topic.
package hometopics

import (
	"context"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"telebrain/domain/hometopic"
	"telebrain/services/telegram"
)

const (
	// startTimeout is how long the start waits for the topics it makes.
	startTimeout = 30 * time.Second
	// retryAfter is how long no topic of a kind is made after making one failed.
	retryAfter = 6 * time.Hour
	// storeTimeout bounds a write to the database, which goes on when the sender gives up.
	storeTimeout = 10 * time.Second
)

// Bot is the part of the Bot API the topics are made with; its messages go where they are told.
type Bot interface {
	CreateTopic(ctx context.Context, chatID int64, name string) (int64, error)
	SendSilently(ctx context.Context, chatID int64, threadID *int64, text string) (int64, error)
}

// Home is the private chat that is split. ThreadID is chat.home_thread_id: when set it is the topic of kind Coordinator,
// which is never made nor replaced.
type Home struct {
	ChatID   int64
	ThreadID *int64
}

// Topics is the split of one home chat. It is safe for concurrent use.
type Topics struct {
	bot   Bot
	store hometopic.Repository
	home  Home
	now   func() time.Time

	// making is held while a topic is made: Telegram may break topics that are made at the same time.
	making sync.Mutex

	// mutex guards the fields below, which mirror the stored topics.
	mutex  sync.Mutex
	active map[hometopic.Kind]int64
	// kinds are the kinds of every topic telebrain made in the chat, former ones too.
	kinds map[int64]hometopic.Kind
	// failed is when making a topic of a kind last failed.
	failed map[hometopic.Kind]time.Time
}

var _ telegram.HomeRouter = (*Topics)(nil)

// Open reads the stored topics of the home chat; now is time.Now when nil.
func Open(ctx context.Context, bot Bot, store hometopic.Repository, home Home, now func() time.Time) (*Topics, error) {
	if now == nil {
		now = time.Now
	}
	topics := &Topics{
		bot: bot, store: store, home: home, now: now,
		active: map[hometopic.Kind]int64{}, kinds: map[int64]hometopic.Kind{}, failed: map[hometopic.Kind]time.Time{},
	}
	stored, err := store.List(ctx, home.ChatID)
	if err != nil {
		return nil, err
	}
	for _, topic := range stored {
		switch topic.Status {
		case hometopic.Refused:
			topics.failed[topic.Kind] = topic.CreatedAt
		case hometopic.Active:
			topics.active[topic.Kind] = topic.ThreadID
			topics.kinds[topic.ThreadID] = topic.Kind
		default:
			topics.kinds[topic.ThreadID] = topic.Kind
		}
	}
	return topics, nil
}

// Fill makes the topics that are missing, one after another, and returns after startTimeout at the latest. The first
// failure ends it; a missing topic is made when a message of its kind is sent.
func (topics *Topics) Fill(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for _, kind := range hometopic.Kinds() {
		if topics.pausedUntil(kind).After(topics.now()) {
			continue
		}
		if _, ready := topics.ensure(ctx, kind); !ready {
			return
		}
	}
}

// Route implements telegram.HomeRouter.
func (topics *Topics) Route(ctx context.Context, chatID int64, threadID *int64, send func(telegram.Destination) (int64, error)) (int64, error) {
	kind, isHome := topics.kindOf(ctx, chatID, threadID)
	if !isHome {
		return send(telegram.Destination{ThreadID: threadID})
	}
	if kind == hometopic.Main {
		return send(telegram.Destination{Placed: true})
	}

	// 1. 現在的主題
	if thread, exists := topics.current(kind); exists {
		sent, err := send(telegram.Destination{ThreadID: &thread, Placed: true})
		if !telegram.IsTopicError(err) {
			return sent, err
		}
		slog.WarnContext(ctx, "a home topic cannot be written", "kind", kind, "thread_id", thread, "error", err)
		topics.retire(ctx, kind, thread)
	}

	// 2. 補建一個，或別人剛補好的；設定指定的主題不補建
	if thread, ready := topics.replacement(ctx, kind); ready {
		sent, err := send(telegram.Destination{ThreadID: &thread, Placed: true})
		if !telegram.IsTopicError(err) {
			return sent, err
		}
		slog.WarnContext(ctx, "a new home topic cannot be written", "kind", kind, "thread_id", thread, "error", err)
		topics.refuse(ctx, kind, thread)
	}

	// 3. 退路：主聊天
	return send(telegram.Destination{FirstLine: kind.FallbackLine(), Placed: true})
}

// Written implements telegram.HomeRouter.
func (topics *Topics) Written(chatID int64, threadID *string) (hometopic.Kind, bool) {
	if chatID != topics.home.ChatID {
		return "", false
	}
	if threadID == nil {
		return hometopic.Main, true
	}
	thread, err := strconv.ParseInt(*threadID, 10, 64)
	if err != nil {
		return "", false
	}
	return topics.made(thread)
}

// HomeThread implements telegram.HomeRouter.
func (topics *Topics) HomeThread() *string {
	if topics.home.ThreadID == nil {
		return nil
	}
	thread := strconv.FormatInt(*topics.home.ThreadID, 10)
	return &thread
}

// kindOf is the kind of a message its caller sends to a chat and topic: the one ctx is marked with for the main
// conversation, the kind of the topic for a home topic; false for every other place.
func (topics *Topics) kindOf(ctx context.Context, chatID int64, threadID *int64) (hometopic.Kind, bool) {
	if chatID != topics.home.ChatID {
		return "", false
	}
	if threadID == nil || *threadID == 0 || topics.home.ThreadID != nil && *threadID == *topics.home.ThreadID {
		return hometopic.Of(ctx), true
	}
	return topics.made(*threadID)
}

// made is the kind of a topic, present or former, that is part of the main conversation.
func (topics *Topics) made(thread int64) (hometopic.Kind, bool) {
	if topics.home.ThreadID != nil && thread == *topics.home.ThreadID {
		return hometopic.Coordinator, true
	}
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	kind, isMade := topics.kinds[thread]
	return kind, isMade
}

// isGiven reports whether the topic of kind is the one the settings name.
func (topics *Topics) isGiven(kind hometopic.Kind) bool {
	return kind == hometopic.Coordinator && topics.home.ThreadID != nil
}

func (topics *Topics) current(kind hometopic.Kind) (int64, bool) {
	if topics.isGiven(kind) {
		return *topics.home.ThreadID, true
	}
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	thread, exists := topics.active[kind]
	return thread, exists
}

// pausedUntil is when a topic of kind may be made again.
func (topics *Topics) pausedUntil(kind hometopic.Kind) time.Time {
	topics.mutex.Lock()
	defer topics.mutex.Unlock()
	failed, hasFailed := topics.failed[kind]
	if !hasFailed {
		return time.Time{}
	}
	return failed.Add(retryAfter)
}

// replacement is the topic a message goes to after the one of its kind was missing or could not be written.
func (topics *Topics) replacement(ctx context.Context, kind hometopic.Kind) (int64, bool) {
	if topics.isGiven(kind) {
		return 0, false
	}
	return topics.ensure(ctx, kind)
}

// ensure is the topic of kind, made when there is none; false when none can be made now. A new topic counts once its
// opening line was sent into it.
func (topics *Topics) ensure(ctx context.Context, kind hometopic.Kind) (int64, bool) {
	topics.making.Lock()
	defer topics.making.Unlock()
	if thread, exists := topics.current(kind); exists {
		return thread, true
	}
	if topics.pausedUntil(kind).After(topics.now()) {
		return 0, false
	}
	thread, err := topics.bot.CreateTopic(ctx, topics.home.ChatID, kind.Name())
	if err != nil {
		slog.WarnContext(ctx, "could not make a home topic", "kind", kind, "error", err)
		topics.refuse(ctx, kind, 0)
		return 0, false
	}
	if _, err := topics.bot.SendSilently(ctx, topics.home.ChatID, &thread, kind.Opening()); err != nil {
		slog.WarnContext(ctx, "a new home topic does not take its opening line", "kind", kind, "thread_id", thread, "error", err)
		topics.refuse(ctx, kind, thread)
		return 0, false
	}
	topics.mutex.Lock()
	topics.active[kind], topics.kinds[thread] = thread, kind
	topics.mutex.Unlock()
	topics.save(ctx, func(ctx context.Context) error {
		return topics.store.Activate(ctx, topics.home.ChatID, kind, thread, topics.now())
	})
	slog.InfoContext(ctx, "made a home topic", "kind", kind, "thread_id", thread)
	return thread, true
}

// retire makes a topic a former one; the topic of the settings stays.
func (topics *Topics) retire(ctx context.Context, kind hometopic.Kind, thread int64) {
	if topics.isGiven(kind) {
		return
	}
	topics.mutex.Lock()
	if topics.active[kind] == thread {
		delete(topics.active, kind)
	}
	topics.mutex.Unlock()
	topics.save(ctx, func(ctx context.Context) error {
		return topics.store.Retire(ctx, topics.home.ChatID, kind, thread, topics.now())
	})
}

// refuse notes that making a topic of kind failed; thread is the topic that was made and cannot be written, 0 for none.
func (topics *Topics) refuse(ctx context.Context, kind hometopic.Kind, thread int64) {
	if topics.isGiven(kind) {
		return
	}
	now := topics.now()
	topics.mutex.Lock()
	topics.failed[kind] = now
	if thread != 0 {
		topics.kinds[thread] = kind
		if topics.active[kind] == thread {
			delete(topics.active, kind)
		}
	}
	topics.mutex.Unlock()
	topics.save(ctx, func(ctx context.Context) error {
		return topics.store.Refuse(ctx, topics.home.ChatID, kind, thread, now)
	})
}

// save runs a write to the database, also when ctx has ended; a failure is logged and the topics in memory go on.
func (topics *Topics) save(ctx context.Context, write func(ctx context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), storeTimeout)
	defer cancel()
	if err := write(ctx); err != nil {
		slog.ErrorContext(ctx, "could not store a home topic", "error", err)
	}
}
