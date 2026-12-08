package userclient

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"telebrain/domain/userclient"
)

// Tuning of the receive task; the zero value is the production tuning.
const (
	// DefaultIdleTimeout is how long an update stream may make no progress before it counts as stalled.
	DefaultIdleTimeout = 300 * time.Second
	// DefaultReconnectBackoff is the wait before a source is reopened after a stall or a normal end.
	DefaultReconnectBackoff = time.Second
	// DefaultFailureBackoff is the wait before a failed connection is tried again.
	DefaultFailureBackoff = 2 * time.Second
	// DefaultQueueCapacity is the size of the queue between the update pump and the consumer.
	DefaultQueueCapacity = 4096
)

// Options tune a Receiver.
type Options struct {
	Idle             time.Duration
	ReconnectBackoff time.Duration
	FailureBackoff   time.Duration
	QueueCapacity    int
	// Budget is the number of failures in a row the session may have; zero is userclient.DefaultFailureBudget.
	Budget int
	// Now is time.Now in production.
	Now func() time.Time
}

func (options Options) withDefaults() Options {
	if options.Idle <= 0 {
		options.Idle = DefaultIdleTimeout
	}
	if options.ReconnectBackoff <= 0 {
		options.ReconnectBackoff = DefaultReconnectBackoff
	}
	if options.FailureBackoff <= 0 {
		options.FailureBackoff = DefaultFailureBackoff
	}
	if options.QueueCapacity <= 0 {
		options.QueueCapacity = DefaultQueueCapacity
	}
	if options.Budget <= 0 {
		options.Budget = userclient.DefaultFailureBudget
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return options
}

// Receiver keeps the user account connected and hands every message it observes to the consumer: it reopens the source
// after an idle stall or a normal end, and when the failures in a row use up the budget it disables the user client,
// raises one alert and stops.
type Receiver struct {
	// Connect opens a source on the saved session.
	Connect userclient.Connect
	// Consumer takes the observed messages.
	Consumer userclient.Consumer
	// Hub receives the health and the dialogs.
	Hub *userclient.Hub
	// Ready reports whether the receive task may run: the user client is configured with a valid session and credentials.
	Ready func(ctx context.Context) bool
	// Disable turns the user client off in the settings, so the settings page asks for a new login.
	Disable func(ctx context.Context) error
	// Alert tells the operator once that the session is lost.
	Alert func(ctx context.Context)
	// Options tune the task.
	Options Options
}

// end says why one connection ended.
type end int

const (
	endStopped end = iota
	endStreamEnded
	endStall
	endExhausted
)

// Run receives until ctx ends, the user client is no longer ready or the retry budget is used up.
func (receiver *Receiver) Run(ctx context.Context) {
	options := receiver.Options.withDefaults()
	supervisor := userclient.NewSupervisor(options.Budget)
	for ctx.Err() == nil {
		if !receiver.Ready(ctx) {
			return
		}
		source, err := receiver.Connect(ctx)
		if err != nil {
			slog.WarnContext(ctx, "the user client could not connect", "error", err)
			if supervisor.Failure() == userclient.Exhausted {
				receiver.exhaust(ctx)
				return
			}
			if !sleep(ctx, options.FailureBackoff) {
				return
			}
			continue
		}
		supervisor.Success()
		result := receiver.receive(ctx, source, options)
		source.Close()
		switch result {
		case endStall:
			receiver.Hub.NoteStallReconnect()
		case endStreamEnded:
		default:
			return
		}
		if !sleep(ctx, options.ReconnectBackoff) {
			return
		}
	}
}

// exhaust disables the user client and raises the alert; it runs once, because the task stops after it.
func (receiver *Receiver) exhaust(ctx context.Context) {
	if err := receiver.Disable(ctx); err != nil {
		slog.ErrorContext(ctx, "could not disable the user client after its session failed", "error", err)
	}
	receiver.Alert(ctx)
}

// receive pumps one source until it stalls, ends, fails past the budget or ctx ends.
func (receiver *Receiver) receive(ctx context.Context, source userclient.Source, options Options) end {
	hub := receiver.Hub
	hub.SetReceiveActive(true)
	if live, isLive := source.(userclient.Live); isLive {
		hub.SetLive(live)
	}
	defer func() {
		hub.SetLive(nil)
		hub.SetReceiveActive(false)
		hub.ClearDialogs()
	}()

	supervisor := userclient.NewSupervisor(options.Budget)
	operator, err := source.Operator(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "the user client could not read the logged-in user", "error", err)
		receiver.exhaust(ctx)
		return endExhausted
	}
	hub.SetOperator(operator)

	// the dialogs are listed beside the pump, never in front of it
	dialogsCtx, cancelDialogs := context.WithCancel(ctx)
	var dialogs sync.WaitGroup
	dialogs.Add(1)
	go func() {
		defer dialogs.Done()
		listed, err := source.Dialogs(dialogsCtx)
		if err != nil {
			slog.WarnContext(ctx, "could not list the recent dialogs", "error", err)
			return
		}
		hub.SetDialogs(listed)
	}()

	queue := make(chan userclient.Observed, options.QueueCapacity)
	consumed := make(chan struct{})
	go func() {
		defer close(consumed)
		for message := range queue {
			receiver.Consumer.Observe(ctx, message)
		}
	}()
	defer func() {
		close(queue)
		<-consumed
		cancelDialogs()
		dialogs.Wait()
	}()

	for {
		if ctx.Err() != nil || !receiver.Ready(ctx) {
			return endStopped
		}
		item, err := source.Next(ctx, options.Idle)
		switch {
		case err == nil:
			hub.NoteProgress(options.Now())
			if item.Message == nil {
				continue
			}
			supervisor.Success()
			if title := item.Message.ChatTitle; title != nil {
				hub.SetChatTitle(item.Message.ChatID, *title)
			}
			select {
			case queue <- *item.Message:
			default:
				slog.WarnContext(ctx, "the observed-message queue is full, the update pump waits for the consumer", "capacity", options.QueueCapacity)
				select {
				case queue <- *item.Message:
				case <-ctx.Done():
					return endStopped
				}
			}
		case ctx.Err() != nil:
			return endStopped
		case isStall(err):
			slog.WarnContext(ctx, "the update stream stalled, reconnecting", "idle", options.Idle)
			return endStall
		case errors.Is(err, userclient.ErrStreamEnded):
			return endStreamEnded
		default:
			slog.WarnContext(ctx, "the user client failed", "error", err)
			if supervisor.Failure() == userclient.Exhausted {
				receiver.exhaust(ctx)
				return endExhausted
			}
		}
	}
}

func isStall(err error) bool {
	var stalled *userclient.StallError
	return errors.As(err, &stalled)
}

// sleep waits for delay; false means ctx ended first.
func sleep(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
