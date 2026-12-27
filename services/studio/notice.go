package studio

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"telebrain/domain/studio"
)

// noticeTimeout is how long one alignment of the notice may take, with its calls to Telegram.
const noticeTimeout = 30 * time.Second

// ErrMessageGone is a message that was deleted or can no longer be edited.
var ErrMessageGone = errors.New("the message can no longer be edited")

// NoticeChannel sends and edits the notice in the operator home.
type NoticeChannel interface {
	// SendNotice sends a new message, without a sound when silent, and returns its id.
	SendNotice(ctx context.Context, view studio.NoticeView, silent bool) (int64, error)
	// EditNotice makes a sent message show view; an error that wraps ErrMessageGone when it cannot be edited any more.
	EditNotice(ctx context.Context, messageID int64, view studio.NoticeView) error
}

// NoticeOptions are what a DecisionNotice runs on.
type NoticeOptions struct {
	// Waiting reads the decisions that wait, the one asked first at the top.
	Waiting func(ctx context.Context) ([]studio.Decision, error)
	Store   studio.DecisionNoticeStore
	Channel NoticeChannel
	// ChatID is the operator home the channel writes to.
	ChatID int64
	// MiniAppURL is the address the button opens; "" is no button.
	MiniAppURL string
	// Audible reports whether a new notice may sound at now.
	Audible func(ctx context.Context, now time.Time) bool
	Now     func() time.Time
}

// DecisionNotice keeps one message in the operator home in line with the decisions that wait for the owner.
type DecisionNotice struct {
	options NoticeOptions

	mutex sync.Mutex
	// running is set while an alignment runs, again when another was asked for meanwhile.
	running bool
	again   bool
	// failure is the last failure that was logged, "" after a success; only the running alignment uses it.
	failure string
	// unsaved is a sent notice that could not be stored; only the running alignment uses it.
	unsaved *studio.DecisionNotice
}

// NewDecisionNotice creates the notice.
func NewDecisionNotice(options NoticeOptions) *DecisionNotice {
	return &DecisionNotice{options: options}
}

// Align makes the notice show the decisions that wait now: it sends the first one, edits the one that stands, and closes
// it when none waits. Only one alignment runs at a time; a call while one runs returns at once, and that one runs once
// more. A failure is logged, and the next call makes up for it.
func (notice *DecisionNotice) Align(ctx context.Context) {
	notice.mutex.Lock()
	if notice.running {
		notice.again = true
		notice.mutex.Unlock()
		return
	}
	notice.running = true
	notice.mutex.Unlock()
	for {
		notice.report(ctx, notice.align(ctx))
		notice.mutex.Lock()
		if !notice.again {
			notice.running = false
			notice.mutex.Unlock()
			return
		}
		notice.again = false
		notice.mutex.Unlock()
	}
}

// report logs a failure once, until another one or a success.
func (notice *DecisionNotice) report(ctx context.Context, err error) {
	if err == nil {
		notice.failure = ""
		return
	}
	if notice.failure != err.Error() {
		notice.failure = err.Error()
		slog.WarnContext(ctx, "the notice of the waiting studio decisions is not up to date", "error", err)
	}
}

func (notice *DecisionNotice) align(parent context.Context) error {
	ctx, cancel := context.WithTimeout(parent, noticeTimeout)
	defer cancel()
	// what was sent is stored also when the time ran out
	keep := context.WithoutCancel(parent)
	options := notice.options
	if notice.unsaved != nil {
		if err := notice.save(keep, *notice.unsaved); err != nil {
			return err
		}
	}
	waiting, err := options.Waiting(ctx)
	if err != nil {
		return err
	}
	standing, stands, err := options.Store.Notice(ctx)
	if err != nil {
		return err
	}
	if stands && standing.ChatID != options.ChatID {
		// the home is another chat now; the message in the former one is left as it is
		if err := options.Store.ClearNotice(ctx); err != nil {
			return err
		}
		stands = false
	}
	if !stands && len(waiting) == 0 {
		return nil
	}
	view := studio.DecisionView(waiting, options.MiniAppURL)
	if !stands {
		return notice.send(ctx, keep, view, !options.Audible(ctx, options.Now()))
	}
	if len(waiting) == 0 {
		if err := options.Channel.EditNotice(ctx, standing.MessageID, view); err != nil && !errors.Is(err, ErrMessageGone) {
			return err
		}
		return options.Store.ClearNotice(keep)
	}
	if standing.Shown.Equal(view) {
		return nil
	}
	err = options.Channel.EditNotice(ctx, standing.MessageID, view)
	switch {
	case errors.Is(err, ErrMessageGone):
		return notice.send(ctx, keep, view, true)
	case err != nil:
		return err
	}
	standing.Shown = view
	return notice.save(keep, standing)
}

// send sends a new notice and stores it with keep.
func (notice *DecisionNotice) send(ctx, keep context.Context, view studio.NoticeView, silent bool) error {
	sent, err := notice.options.Channel.SendNotice(ctx, view, silent)
	if err != nil {
		return err
	}
	return notice.save(keep, studio.DecisionNotice{ChatID: notice.options.ChatID, MessageID: sent, Shown: view, SentAt: notice.options.Now()})
}

// save stores what a message shows; what could not be stored is stored by the next alignment, so no message is sent
// twice for it.
func (notice *DecisionNotice) save(ctx context.Context, shown studio.DecisionNotice) error {
	if err := notice.options.Store.SaveNotice(ctx, shown); err != nil {
		notice.unsaved = &shown
		return err
	}
	notice.unsaved = nil
	return nil
}
