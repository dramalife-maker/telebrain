// Package events serves the console's server-sent event stream.
package events

import (
	"time"

	"telebrain/services/events"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/sse"
)

const (
	// defaultHeartbeatInterval is below the 25 seconds the console tolerates; a heartbeat write is also
	// how a closed connection is noticed and its slot freed.
	defaultHeartbeatInterval = 10 * time.Second
	emptyPayload             = "{}"
	helloEvent               = "hello"
	resyncEvent              = "resync"
)

// Controller streams hub topics to the console.
type Controller struct {
	hub               *events.Hub
	heartbeatInterval time.Duration
}

// Option customizes a Controller.
type Option func(*Controller)

// WithHeartbeatInterval sets how often an idle stream writes a comment line.
func WithHeartbeatInterval(interval time.Duration) Option {
	return func(controller *Controller) { controller.heartbeatInterval = interval }
}

// NewController creates the controller.
func NewController(hub *events.Hub, opts ...Option) *Controller {
	controller := &Controller{hub: hub, heartbeatInterval: defaultHeartbeatInterval}
	for _, opt := range opts {
		opt(controller)
	}
	return controller
}

// Get opens GET /api/events: a hello event, then one event per changed topic, a resync event when
// the subscriber fell behind, and a heartbeat comment at least every 25 seconds (default every 10).
// It answers 503 when 16 streams are already open.
func (controller *Controller) Get(ctx fiber.Ctx) error {
	subscription, isAccepted := controller.hub.Subscribe()
	if !isAccepted {
		return errorpkg.ErrServiceUnavailable.Err().WithMessage("事件串流連線數已達上限")
	}
	return sse.New(sse.Config{
		HeartbeatInterval: controller.heartbeatInterval,
		Handler: func(_ fiber.Ctx, stream *sse.Stream) error {
			if err := stream.Event(sse.Event{Name: helloEvent, Data: emptyPayload}); err != nil {
				return err
			}
			for {
				select {
				case <-stream.Done():
					return nil
				case topic := <-subscription.Topics():
					if err := stream.Event(sse.Event{Name: string(topic), Data: emptyPayload}); err != nil {
						return err
					}
				case <-subscription.Lagged():
					if err := stream.Event(sse.Event{Name: resyncEvent, Data: emptyPayload}); err != nil {
						return err
					}
				}
			}
		},
		OnClose: func(fiber.Ctx, error) { controller.hub.Unsubscribe(subscription) },
	})(ctx)
}
