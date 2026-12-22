package natsqueue

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"time"

	"arkoren.dev/core/service/queue"
	receipt "arkoren.dev/driver/nats/natsqueue/internal/delivery"
	"github.com/nats-io/nats.go"
)

// identifyMessage generates an ID when message does not have one.
func identifyMessage(message queue.Message) (queue.Message, error) {
	if message.ID != "" {
		return message, nil
	}

	id, err := newMessageID()

	if err != nil {
		return queue.Message{}, err
	}

	message.ID = id

	return message, nil
}

// marshalMessage encodes the complete job message envelope for publication.
func marshalMessage(message queue.Message) ([]byte, error) {
	body, err := json.Marshal(message)

	if err != nil {
		return nil, fmt.Errorf("marshal job message: %w", err)
	}

	return body, nil
}

// newMessageID returns a cryptographically random, URL-safe message ID.
func newMessageID() (string, error) {
	value := make([]byte, messageIDLength)

	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("generate job message ID: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(value), nil
}

// decodeMessage decodes received and applies JetStream delivery metadata.
func decodeMessage(queueName string, received *nats.Msg) (queue.Message, error) {
	message, err := decodeMessageBody(received)

	if err != nil {
		return queue.Message{}, err
	}

	attempts, err := deliveryAttempts(received)

	if err != nil {
		return queue.Message{}, err
	}

	return applyDeliveryMetadata(message, queueName, attempts, received), nil
}

// decodeMessageBody validates and decodes a JetStream message body.
func decodeMessageBody(received *nats.Msg) (queue.Message, error) {
	if received == nil {
		return queue.Message{}, fmt.Errorf("%w: nil message", ErrInvalidDelivery)
	}

	var message queue.Message

	if err := json.Unmarshal(received.Data, &message); err != nil {
		return queue.Message{}, fmt.Errorf("%w: unmarshal job message: %w", ErrInvalidDelivery, err)
	}

	return message, nil
}

// applyDeliveryMetadata applies broker-controlled queue, attempt, and ID values.
func applyDeliveryMetadata(message queue.Message, jobQueue string, attempts int, received *nats.Msg) queue.Message {
	message.Queue = jobQueue
	message.Attempts = attempts

	if message.ID == "" {
		message.ID = received.Header.Get(nats.MsgIdHdr)
	}

	return message
}

// deliveryAttempts returns the number of times received has been delivered.
func deliveryAttempts(received *nats.Msg) (int, error) {
	metadata, err := received.Metadata()

	if err != nil {
		return 0, fmt.Errorf("%w: JetStream metadata: %w", ErrInvalidDelivery, err)
	}

	if metadata.NumDelivered > uint64(^uint(0)>>1) {
		return 0, fmt.Errorf("%w: delivery attempt overflow", ErrInvalidDelivery)
	}

	return int(metadata.NumDelivered), nil
}

// delivery tracks one JetStream message and its settlement state.
type delivery struct {
	// driver owns the JetStream connection used for settlement.
	driver *Driver
	// received is the JetStream message being delivered.
	received *nats.Msg
	// message is the decoded job message exposed to the handler.
	message queue.Message
	// rawMessage retains an undecodable message body for failure reporting.
	rawMessage string
	// state owns heartbeat publication and settlement admission.
	state receipt.State
}

// newDelivery constructs a delivery for received or returns nil when it is absent.
func newDelivery(driver *Driver, received *nats.Msg, message queue.Message) *delivery {
	if received == nil {
		return nil
	}

	return &delivery{
		driver:   driver,
		received: received,
		message:  message,
	}
}

// Message returns an independent job envelope, copying Payload and Metadata.
// Mutating a returned record cannot change settlement or later Message calls.
//
// Example:
//
//	message := delivery.Message()
//	message.Metadata = nil
//	_ = message.Name
func (delivery *delivery) Message() queue.Message {
	message := delivery.message
	message.Payload = slices.Clone(message.Payload)
	message.Metadata = maps.Clone(message.Metadata)

	return message
}

// Acknowledge acknowledges this delivery to prevent redelivery.
// The native acknowledgement uses ctx; a failed operation can be attempted again.
//
// Example:
//
//	if err := delivery.Acknowledge(ctx); err != nil {
//		return err
//	}
func (delivery *delivery) Acknowledge(ctx context.Context) error {
	return delivery.settle(ctx, func() error {
		return delivery.received.Ack(nats.Context(ctx))
	})
}

// Retry negatively acknowledges this delivery for immediate or delayed redelivery.
// Zero is immediate; negative delays return ErrUnsupportedRetryDelay. Progress
// renewal is serialized before settlement so it cannot shorten a delayed retry.
//
// Example:
//
//	if err := delivery.Retry(ctx, time.Minute); err != nil {
//		return err
//	}
func (delivery *delivery) Retry(ctx context.Context, delay time.Duration) error {
	if delay < 0 {
		return fmt.Errorf("%w: %s", ErrUnsupportedRetryDelay, delay)
	}

	return delivery.settle(ctx, func() error {
		if delay == 0 {
			return delivery.received.Nak(nats.Context(ctx))
		}

		return delivery.received.NakWithDelay(delay, nats.Context(ctx))
	})
}

// Reject terminates this delivery (JetStream Term), so it is never redelivered.
// This is not a universal JetStream dead-letter operation; ctx controls the request.
//
// Example:
//
//	if err := delivery.Reject(ctx); err != nil {
//		return err
//	}
func (delivery *delivery) Reject(ctx context.Context) error {
	return delivery.settle(ctx, func() error {
		return delivery.received.Term(nats.Context(ctx))
	})
}

// Fail publishes a terminal failure when configured and acknowledges this delivery.
// Failure publication must succeed first. Without a FailureSubject it logs the
// error then acknowledges; connection loss can still make settlement uncertain.
//
// Example:
//
//	if err := delivery.Fail(ctx, errors.New("unsupported payload")); err != nil {
//		return err
//	}
func (delivery *delivery) Fail(ctx context.Context, err error) error {
	return delivery.settle(ctx, func() error {
		if err := delivery.publishFailure(ctx, err); err != nil {
			return err
		}

		return delivery.received.Ack(nats.Context(ctx))
	})
}

// publishFailure records err as a failure message when a subject is configured.
func (delivery *delivery) publishFailure(ctx context.Context, err error) error {
	if delivery.driver.failureSubject == "" {
		delivery.driver.logger.ErrorContext(ctx, "JetStream job delivery failed", "error", err, "queue", delivery.message.Queue, "job_id", delivery.message.ID)

		return nil
	}

	return delivery.publishFailureMessage(ctx, err)
}

// publishFailureMessage serializes and publishes a configured failure envelope.
func (delivery *delivery) publishFailureMessage(ctx context.Context, err error) error {
	body, err := json.Marshal(failureMessage{
		Message:    delivery.message,
		Error:      errorText(err),
		RawMessage: delivery.rawMessage,
	})

	if err != nil {
		return fmt.Errorf("marshal job failure: %w", err)
	}

	_, err = delivery.driver.jetStream.PublishMsg(delivery.failurePublication(body), nats.Context(ctx))

	if err != nil {
		return fmt.Errorf("publish job failure: %w", err)
	}

	return nil
}

// failurePublication creates a failure publication with the derived message ID.
func (delivery *delivery) failurePublication(body []byte) *nats.Msg {
	publication := nats.NewMsg(delivery.driver.failureSubject)
	publication.Data = body

	if delivery.message.ID != "" {
		publication.Header.Set(nats.MsgIdHdr, delivery.message.ID+":failure")
	}

	return publication
}

// failureMessage contains the application-level terminal failure envelope.
type failureMessage struct {
	// Message is the job message whose processing failed.
	Message queue.Message `json:"message"`
	// Error describes the processing failure.
	Error string `json:"error"`
	// RawMessage contains the original body when it could not be decoded.
	RawMessage string `json:"raw_message,omitzero"`
}

// errorText returns err's text, or a generic description for nil. Failure
// envelopes are application data, not redacted diagnostics; restrict access.
func errorText(err error) string {
	if err == nil {
		return "job failed"
	}

	return err.Error()
}
