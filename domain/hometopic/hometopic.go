// Package hometopic is the split of the owner's private chat with the bot into topics: the kinds of messages, the topic
// of each kind, and which kind a message in the making is.
package hometopic

import (
	"context"
	"time"
)

// Kind is what a home topic holds.
type Kind string

// Kinds of home topics, and Main, the private chat without a topic, which is never stored.
const (
	Coordinator Kind = "coordinator"
	Summaries   Kind = "summaries"
	Studio      Kind = "studio"
	Todos       Kind = "todos"
	Inbox       Kind = "inbox"
	Main        Kind = "main"
)

// Kinds are the topics of a home chat in the order they are created.
func Kinds() []Kind { return []Kind{Coordinator, Summaries, Studio, Todos, Inbox} }

// Name is the title of the topic of kind; "" for Main and an unknown kind.
func (kind Kind) Name() string {
	switch kind {
	case Coordinator:
		return "跟協調者聊天"
	case Summaries:
		return "群組摘要"
	case Studio:
		return "工作室回報"
	case Todos:
		return "待辦與提醒"
	case Inbox:
		return "收件匣"
	default:
		return ""
	}
}

// Opening is the first line of a new topic of kind: what arrives there.
func (kind Kind) Opening() string {
	switch kind {
	case Coordinator:
		return "平常聊天在這裡：協調者的回答、開機問候和其他通知。"
	case Summaries:
		return "整理過的群組摘要會送到這裡，不會響。"
	case Studio:
		return "工作室做完、卡住或需要你決定時，會在這裡說。"
	case Todos:
		return "提醒、每日簡報、排程的結果和待辦確認清單會送到這裡。"
	case Inbox:
		return "收件匣的建議、同事轉來的問題和習慣提案會送到這裡。"
	default:
		return ""
	}
}

// FallbackLine is put first in a message of kind that went to the main chat because its topic could not be written.
func (kind Kind) FallbackLine() string {
	return "（「" + kind.Name() + "」主題暫時送不進去，先送到這裡）"
}

// Status is the state of a stored topic.
type Status string

// Statuses of a stored topic.
const (
	// Active is the topic messages of the kind go to.
	Active Status = "active"
	// Retired is a former topic of the kind; the owner may still write in it.
	Retired Status = "retired"
	// Refused has no topic: it is when making a topic of the kind last failed.
	Refused Status = "refused"
)

// Topic is a stored home topic.
type Topic struct {
	Kind Kind
	// ThreadID is 0 for a refused one.
	ThreadID  int64
	Status    Status
	CreatedAt time.Time
}

// Repository stores the home topics of the chats telebrain has had as its home.
type Repository interface {
	// List returns every topic and refusal of a chat in the order they were first stored.
	List(ctx context.Context, chatID int64) ([]Topic, error)
	// Activate stores a topic as the active one of its kind; a former active one is retired. A topic stored with another
	// kind is an error.
	Activate(ctx context.Context, chatID int64, kind Kind, threadID int64, at time.Time) error
	// Retire makes a topic a former one. A topic stored with another kind is an error.
	Retire(ctx context.Context, chatID int64, kind Kind, threadID int64, at time.Time) error
	// Refuse stores that making a topic of the kind failed at that time, in place of the time before. threadID is the
	// topic that was made and could not be written, which is stored as a former one, or 0 when none was made.
	Refuse(ctx context.Context, chatID int64, kind Kind, threadID int64, at time.Time) error
}

type kindKey struct{}

// To marks the messages sent with the returned context as kind; a mark set later wins. An answer to the owner is marked
// with the topic the owner wrote in, or Main.
func To(ctx context.Context, kind Kind) context.Context {
	return context.WithValue(ctx, kindKey{}, kind)
}

// Of is the kind the messages sent with ctx are marked as; Coordinator when nothing marked them.
func Of(ctx context.Context) Kind {
	if kind, marked := ctx.Value(kindKey{}).(Kind); marked {
		return kind
	}
	return Coordinator
}
