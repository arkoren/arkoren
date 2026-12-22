package rabbitmqqueue

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"

	"arkoren.dev/core/service/queue"
	receipt "arkoren.dev/driver/rabbitmq/rabbitmqqueue/internal/delivery"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// deliveryMessage decodes received and supplies broker-controlled job metadata.
func deliveryMessage(queueName string, received amqp091.Delivery) (queue.Message, error) {
	var message queue.Message

	if err := json.Unmarshal(received.Body, &message); err != nil {
		return queue.Message{
			Queue: queueName,
		}, fmt.Errorf("%w: unmarshal job message: %w", ErrInvalidDelivery, err)
	}

	message.Queue = queueName
	message.ID = cmp.Or(received.MessageId, message.ID)
	message.Attempts = attempts(received.Headers, received.Redelivered)

	return message, nil
}

// attempts derives the current attempt count from AMQP delivery metadata.
// Quorum queues count every redelivery, including after a worker crash, in
// x-delivery-count; classic queues only flag a redelivery, which counts once.
func attempts(headers amqp091.Table, redelivered bool) int {
	attempt := max(headerAttempt(headers), 1)

	if count := deliveryCount(headers); count > 0 {
		return attempt + min(count, math.MaxInt-attempt)
	}

	if redelivered {
		attempt = min(attempt, math.MaxInt-1) + 1
	}

	return attempt
}

// deliveryCount reads the quorum-queue x-delivery-count header.
func deliveryCount(headers amqp091.Table) int {
	switch count := headers["x-delivery-count"].(type) {
	case int32:
		return int(count)
	case int64:
		return int64Attempt(count)
	}

	return 0
}

// headerAttempt reads a valid positive attempt count from headers.
func headerAttempt(headers amqp091.Table) int {
	value, ok := headers[attemptHeader]

	if !ok {
		return 0
	}

	switch attempt := value.(type) {
	case int32:
		return int(attempt)
	case int64:
		return int64Attempt(attempt)
	case string:
		return stringAttempt(attempt)
	}

	return 0
}

// int64Attempt converts a valid AMQP int64 attempt count.
func int64Attempt(value int64) int {
	if value <= 0 {
		return 0
	}

	if value > math.MaxInt {
		return 0
	}

	return int(value)
}

// stringAttempt converts a valid AMQP string attempt count.
func stringAttempt(value string) int {
	parsed, err := strconv.Atoi(value)

	if err != nil {
		return 0
	}

	if parsed <= 0 {
		return 0
	}

	return parsed
}

// publishing creates a persistent AMQP message for an initial job attempt.
func publishing(id string, body []byte, attempt int) amqp091.Publishing {
	return amqp091.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp091.Persistent,
		MessageId:    id,
		Headers: amqp091.Table{
			attemptHeader: int64(attempt),
		},
		Body: slices.Clone(body),
	}
}

// delivery adapts one AMQP message to the [queue.Delivery] settlement contract.
type delivery struct {
	// driver publishes retries and failures using the configured topology.
	driver *Driver
	// received retains native acknowledgement and delivery metadata.
	received amqp091.Delivery
	// message is the decoded portable envelope returned by Message.
	message queue.Message
	// state owns settlement admission independently of publisher state.
	state receipt.State
}

// Message returns the portable envelope with independent payload and metadata
// containers. Handler edits cannot change a later retry or failure archive.
func (delivery *delivery) Message() queue.Message {
	message := delivery.message
	message.Payload = slices.Clone(message.Payload)
	message.Metadata = maps.Clone(message.Metadata)

	return message
}

// Acknowledge confirms successful processing of the delivery.
func (delivery *delivery) Acknowledge(ctx context.Context) error {
	return delivery.settle(ctx, func() error {
		return delivery.received.Ack(false)
	})
}

// Retry requeues the delivery immediately or through a durable delayed retry queue.
func (delivery *delivery) Retry(ctx context.Context, delay time.Duration) error {
	delay = delivery.retryDelay(delay)

	if !delivery.validRetryDelay(delay) {
		return fmt.Errorf("%w: %s", ErrUnsupportedRetryDelay, delay)
	}

	if delay == 0 {
		return delivery.settle(ctx, delivery.requeue)
	}

	return delivery.settle(ctx, func() error {
		return delivery.delayedRetryAndAcknowledge(ctx, delay)
	})
}

// retryDelay replaces an omitted delay with the driver default.
func (delivery *delivery) retryDelay(delay time.Duration) time.Duration {
	if delay == 0 {
		return delivery.driver.config.RetryDelay
	}

	return delay
}

// validRetryDelay reports whether delay satisfies configured and AMQP limits.
func (delivery *delivery) validRetryDelay(delay time.Duration) bool {
	if delay < 0 {
		return false
	}

	if delivery.exceedsMaximumRetryDelay(delay) {
		return false
	}

	return retryMilliseconds(delay) <= math.MaxUint32
}

// exceedsMaximumRetryDelay reports whether delay exceeds the configured maximum.
func (delivery *delivery) exceedsMaximumRetryDelay(delay time.Duration) bool {
	if delivery.driver.config.MaxRetryDelay == 0 {
		return false
	}

	return delay > delivery.driver.config.MaxRetryDelay
}

// requeue negatively acknowledges the current delivery for immediate redelivery.
func (delivery *delivery) requeue() error {
	return delivery.received.Nack(false, true)
}

// delayedRetryAndAcknowledge publishes a retry before acknowledging its source.
func (delivery *delivery) delayedRetryAndAcknowledge(ctx context.Context, delay time.Duration) error {
	return receipt.Transfer(func() error {
		return delivery.delayedRetry(ctx, delay)
	}, func() error {
		return delivery.received.Ack(false)
	})
}

// Reject terminally rejects the delivery without requeueing it.
func (delivery *delivery) Reject(ctx context.Context) error {
	return delivery.settle(ctx, func() error {
		return delivery.received.Reject(false)
	})
}

// Fail records the failure when configured, then terminally settles the delivery.
func (delivery *delivery) Fail(ctx context.Context, err error) error {
	return delivery.settle(ctx, func() error {
		if delivery.driver.config.FailureQueue == "" {
			return delivery.received.Reject(false)
		}

		body, marshalErr := json.Marshal(failureMessage{
			Message:    delivery.message,
			Error:      errorText(err),
			RawMessage: string(delivery.received.Body),
		})

		if marshalErr != nil {
			return fmt.Errorf("marshal AMQP job failure: %w", marshalErr)
		}

		return receipt.Transfer(func() error {
			if publishErr := delivery.driver.publish(ctx, "", delivery.driver.config.FailureQueue, publishing(delivery.message.ID, body, delivery.message.Attempts)); publishErr != nil {
				return fmt.Errorf("publish AMQP job failure: %w", publishErr)
			}

			return nil
		}, func() error {
			return delivery.received.Ack(false)
		})
	})
}

// delayedRetry publishes the next attempt to a durable TTL queue, checking both
// mandatory routing and confirmation. Its caller acknowledges the original only
// after success. This protects the client-side handoff, not subsequent broker
// dead-letter forwarding; see the package's conditional durability requirements.
func (delivery *delivery) delayedRetry(ctx context.Context, delay time.Duration) error {
	consumer, err := delivery.driver.queue(delivery.message.Queue)

	if err != nil {
		return err
	}

	return delivery.driver.publishDelayed(ctx, consumer, delivery.message, delay)
}

// settle executes one delivery settlement operation at most once.
func (delivery *delivery) settle(ctx context.Context, operation func() error) error {
	return delivery.state.Settle(ctx, ErrDeliverySettled, operation)
}

// failureMessage is the durable envelope sent to a configured failure queue.
type failureMessage struct {
	// Message preserves the portable envelope when decoding succeeded.
	Message queue.Message `json:"message"`
	// Error records the handler or decoding failure for inspection.
	Error string `json:"error"`
	// RawMessage retains the original body, including for successfully decoded
	// envelopes. Failure archives therefore contain application data twice.
	RawMessage string `json:"raw_message,omitzero"`
}

// errorText returns a stable failure description for a job error.
func errorText(err error) string {
	if err == nil {
		return "job failed"
	}

	return err.Error()
}
