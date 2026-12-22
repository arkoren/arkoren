package natsqueue

import (
	"context"
	"errors"
	"fmt"
	"time"

	"arkoren.dev/core/service/queue"
	"github.com/nats-io/nats.go"
)

// consume validates its handler, binds a pull consumer, and processes messages.
func (driver *Driver) consume(ctx context.Context, jobQueue string, handler queue.DeliveryHandler) error {
	if handler == nil {
		return ErrInvalidHandler
	}

	configuredQueue, err := driver.queue(jobQueue)

	if err != nil {
		return err
	}

	subscription, err := driver.bindConsumer(ctx, configuredQueue)

	if err != nil {
		return fmt.Errorf("bind JetStream pull consumer: %w", err)
	}

	defer func() {
		// Preserve the consumption result while releasing the pull subscription.
		_ = subscription.Unsubscribe()
	}()

	return driver.consumeSubscription(ctx, jobQueue, subscription, handler)
}

// bindConsumer explicitly validates the current native consumer using ctx. The
// SDK's implicit PullSubscribe lookup ignores both SubOpt Context and default
// JetStream context, so skip only that duplicate lookup after our own succeeds.
// Bind forbids creation or overwrite. Explicit acknowledgement policy/pending
// limits populate local SDK state without changing the durable. Do not bind the
// subscription worker to ctx: accepted deliveries must remain settleable while
// application handlers finish cancellation and perform detached settlement.
func (driver *Driver) bindConsumer(ctx context.Context, configuredQueue Queue) (*nats.Subscription, error) {
	jetStream, err := driver.started()

	if err != nil {
		return nil, err
	}

	info, err := jetStream.ConsumerInfo(driver.stream, configuredQueue.Durable, nats.Context(ctx))

	if err != nil {
		return nil, fmt.Errorf("inspect consumer before binding: %w", err)
	}

	if err := validateConsumer(driver.config, configuredQueue, info.Config); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return jetStream.PullSubscribe(configuredQueue.Subject, configuredQueue.Durable,
		nats.Bind(driver.stream, configuredQueue.Durable), nats.SkipConsumerLookup(),
		nats.AckExplicit(), nats.MaxAckPending(info.Config.MaxAckPending))
}

// consumeSubscription repeatedly fetches and handles batches from subscription.
func (driver *Driver) consumeSubscription(
	ctx context.Context,
	jobQueue string,
	subscription *nats.Subscription,
	handler queue.DeliveryHandler,
) error {
	for {
		messages, err := fetchMessages(ctx, subscription, driver.batch)

		if err != nil {
			return err
		}

		driver.handleMessages(ctx, jobQueue, messages, handler)
	}
}

// fetchWait bounds native pull requests independently of acknowledgement timing.
// Provisioning uses the same upper limit; existing consumers must leave it
// unlimited or allow at least this duration. The caller's earlier deadline wins.
const fetchWait = 10 * time.Second

// fetchMessages retrieves a batch and preserves context cancellation errors.
// An empty fetch (the pull request expired with no messages) and a fetch
// interrupted by a reconnect are normal: they return no messages, so an idle
// worker keeps polling instead of exiting.
func fetchMessages(ctx context.Context, subscription *nats.Subscription, batch int) ([]*nats.Msg, error) {
	fetchContext, cancel := context.WithTimeout(ctx, fetchWait)
	defer cancel()

	messages, err := subscription.Fetch(batch, nats.Context(fetchContext))

	if err == nil {
		return messages, nil
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	if errors.Is(err, nats.ErrTimeout) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, nats.ErrFetchDisconnected) {
		return nil, nil
	}

	return nil, fmt.Errorf("fetch JetStream job messages: %w", err)
}

// handleMessages reserves heartbeat state for the entire fetched batch before
// invoking handlers sequentially. Settlement and renewals share each delivery's
// mutex, so no progress publication can follow a delayed negative acknowledgement.
// Connection failures can still cause redelivery; handlers must be idempotent.
func (driver *Driver) handleMessages(ctx context.Context, jobQueue string, messages []*nats.Msg, handler queue.DeliveryHandler) {
	deliveries := make([]*delivery, len(messages))
	stops := make([]func(), len(messages))
	defer func() {
		for _, stop := range stops {
			stop()
		}
	}()

	for i, received := range messages {
		deliveries[i] = newDelivery(driver, received, queue.Message{Queue: jobQueue})
		stops[i] = deliveries[i].keepAlive(ctx)
	}

	for i, delivery := range deliveries {
		if ctx.Err() != nil {
			return
		}

		driver.handle(ctx, jobQueue, delivery, handler)
		stops[i]()
	}
}

// handle decodes received and invokes handler or records a terminal failure.
func (driver *Driver) handle(ctx context.Context, jobQueue string, delivery *delivery, handler queue.DeliveryHandler) {
	message, err := decodeMessage(jobQueue, delivery.received)

	if err != nil {
		delivery.rawMessage = string(delivery.received.Data)

		if err := delivery.Fail(ctx, err); err != nil {
			driver.logger.ErrorContext(ctx, "failed invalid JetStream job message", "error", err, "queue", jobQueue)
		}

		return
	}

	delivery.message = message

	if err := handler(ctx, delivery); err != nil {
		driver.logger.ErrorContext(ctx, "JetStream job delivery handler failed", "error", err, "queue", jobQueue, "job_id", message.ID)
	}
}
