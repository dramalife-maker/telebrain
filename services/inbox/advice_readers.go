package inbox

import (
	"context"

	domain "telebrain/domain/inbox"
)

// DeliveryAwaiter returns once no advice notice is between its send and the record of its delivery; *AdviceRunner
// implements it.
type DeliveryAwaiter interface {
	AwaitDelivery()
}

// AwaitingAdvice is the advice repository of the readers of delivered advice: the console, the button callbacks and the
// brain's advice tools. A read that may ask for an advice whose notice was just sent waits for its delivery to be
// recorded first. The runner itself uses the repository underneath, which does not wait.
type AwaitingAdvice struct {
	domain.AdviceRepository
	Delivery DeliveryAwaiter
}

var _ domain.AdviceRepository = (*AwaitingAdvice)(nil)

// Get implements domain.AdviceRepository; every read of one advice by id goes through it.
func (advice *AwaitingAdvice) Get(ctx context.Context, id int64) (domain.AdviceBatch, error) {
	advice.Delivery.AwaitDelivery()
	return advice.AdviceRepository.Get(ctx, id)
}

// ListActive implements domain.AdviceRepository; the console lists only advice that was delivered.
func (advice *AwaitingAdvice) ListActive(ctx context.Context) ([]domain.AdviceBatch, error) {
	advice.Delivery.AwaitDelivery()
	return advice.AdviceRepository.ListActive(ctx)
}
