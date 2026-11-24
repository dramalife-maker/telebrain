package userclient

import (
	"context"

	"telebrain/domain/userclient"
)

// Consumers is a userclient.Consumer that hands each observed message to every consumer in order.
type Consumers []userclient.Consumer

// Observe implements userclient.Consumer.
func (consumers Consumers) Observe(ctx context.Context, message userclient.Observed) {
	for _, consumer := range consumers {
		consumer.Observe(ctx, message)
	}
}
