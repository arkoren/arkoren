package rabbitmqqueue

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"math"
	"strconv"
	"time"

	"arkoren.dev/core/service/queue"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	"arkoren.dev/driver/rabbitmq/rabbitmqqueue/internal/topology"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// normalizeRetryConfig validates retry settings before copying queue configuration.
func normalizeRetryConfig(config settings) (settings, error) {
	if !validRetryDelay(config.RetryDelay) {
		return emptyDriverConfig(), fmt.Errorf("%w: invalid retry delay", ErrInvalidConfig)
	}

	if !validMaxRetryDelay(config.MaxRetryDelay) {
		return emptyDriverConfig(), fmt.Errorf("%w: invalid maximum retry delay", ErrInvalidConfig)
	}

	if config.MaxRetryDelay > 0 && config.RetryDelay > config.MaxRetryDelay {
		return emptyDriverConfig(), fmt.Errorf("%w: retry delay exceeds maximum retry delay", ErrInvalidConfig)
	}

	return normalizeAMQPQueues(config)
}

// validRetryDelay reports whether delay fits AMQP message expiration limits.
func validRetryDelay(delay time.Duration) bool {
	if delay < 0 {
		return false
	}

	return retryMilliseconds(delay) <= math.MaxUint32
}

// validMaxRetryDelay reports whether a configured maximum delay is representable.
func validMaxRetryDelay(delay time.Duration) bool {
	if delay < 0 {
		return false
	}

	if delay == 0 {
		return true
	}

	return retryMilliseconds(delay) <= math.MaxUint32
}

// retryQueue names a TTL retry queue and carries its declaration arguments.
type retryQueue struct {
	// name identifies the durable queue for one rounded retry delay.
	name string
	// arguments route expired messages back to the work exchange.
	arguments amqp091.Table
}

// publishDelayed declares a retry queue and publishes the next delayed attempt.
// delay is rounded up with [retryBucket] so the set of retry queues stays small.
func (driver *Driver) publishDelayed(ctx context.Context, consumer Queue, message queue.Message, delay time.Duration) error {
	delay = retryBucket(delay)
	body, err := json.Marshal(message)

	if err != nil {
		return fmt.Errorf("marshal retry job message: %w", err)
	}

	retry := &retryQueue{
		name:      retryQueueName(consumer.Name, delay),
		arguments: retryQueueArguments(driver.config.Exchange, consumer.RoutingKey, delay),
	}

	if err := driver.declareRetry(ctx, retry); err != nil {
		return err
	}

	return driver.publish(ctx, "", retry.name, delayedPublishing(message.ID, body, min(message.Attempts, math.MaxInt-1)+1, delay))
}

// declareRetry serializes retry topology RPCs with the publishing channel's
// other operations. Its gate can be acquired with a canceled context without
// waiting for an unrelated publisher; identities and declaration arguments stay
// unchanged from existing retry queues.
func (driver *Driver) declareRetry(ctx context.Context, retry *retryQueue) error {
	select {
	case driver.publishGate <- struct{}{}:
		defer func() { <-driver.publishGate }()
	case <-ctx.Done():
		return ctx.Err()
	}

	driver.mu.Lock()
	publisher := driver.publisher
	abort := driver.abort
	closed := driver.closed
	driver.mu.Unlock()

	if closed {
		return ErrDriverClosed
	}

	if publisher == nil {
		return ErrNotStarted
	}

	return amqpconn.Run(ctx, abort, func() error {
		_, err := publisher.QueueDeclare(retry.name, true, false, false, false, retry.arguments)

		return err
	})
}

// retryBucket rounds delay up to a bucket boundary: whole seconds below a
// minute, 15 seconds below an hour, 5 minutes below a day, and hours beyond,
// capped at the AMQP TTL limit. Each distinct delay gets its own broker queue,
// so bucketing bounds the queue count even for jittered backoff functions.
// Rounding is always upward because a retry delay is a lower bound.
func retryBucket(delay time.Duration) time.Duration {
	return topology.Bucket(delay)
}

// retryQueueName returns the durable retry queue name for delay.
func retryQueueName(consumer string, delay time.Duration) string {
	return topology.Name(consumer, delay)
}

// retryQueueArguments returns dead-letter settings that route expired retries
// to work. Each distinct delay gets its own queue, so x-expires deletes queues
// that stop being used instead of letting them accumulate.
func retryQueueArguments(exchange, routingKey string, delay time.Duration) amqp091.Table {
	return topology.Arguments(exchange, routingKey, delay)
}

// delayedPublishing creates an AMQP message that expires after delay. It
// starts from a fresh [publishing] and so never carries over headers that the
// broker added to the received delivery (x-delivery-count, x-death); queue
// metadata and trace propagation travel in the message body, not in headers.
func delayedPublishing(id string, body []byte, attempt int, delay time.Duration) amqp091.Publishing {
	message := publishing(id, body, attempt)
	message.Expiration = strconv.FormatInt(retryMilliseconds(delay), 10)

	return message
}

// retryMilliseconds rounds delay up to an AMQP-compatible TTL in milliseconds.
func retryMilliseconds(delay time.Duration) int64 {
	return topology.Milliseconds(delay)
}
