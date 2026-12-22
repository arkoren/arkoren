package rabbitmqqueue

import (
	"context"
	"encoding/json/v2"
	"fmt"

	"arkoren.dev/core/service/queue"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// openPublisher opens the publisher channel, declares topology, and enables
// confirms.
func openPublisher(connection *amqp091.Connection, config settings) (*amqp091.Channel, error) {
	publisher, err := connection.Channel()

	if err != nil {
		return nil, fmt.Errorf("open AMQP publisher channel: %w", err)
	}

	if err := declareTopology(publisher, config); err != nil {
		// Preserve the topology failure while releasing the unusable channel.
		_ = publisher.Close()

		return nil, err
	}

	if err := publisher.Confirm(false); err != nil {
		// Preserve the confirmation setup failure while releasing the channel.
		_ = publisher.Close()

		return nil, fmt.Errorf("enable AMQP publisher confirms: %w", err)
	}

	return publisher, nil
}

// Dispatch serializes message as a [queue.Message] and persistently publishes
// it to the configured routing key. Message.Queue must identify a configured
// logical queue; only the trusted map selects physical broker destinations.
// A successful mandatory publish confirms acceptance by a queue, not processing
// or later TTL dead-letter forwarding. Cancellation can leave acceptance unknown.
//
// Example:
//
//	err := driver.Dispatch(ctx, queue.Message{ID: "job-1", Name: "email", Queue: "emails", Payload: []byte(`{}`)})
//	if err != nil {
//		return err
//	}
func (driver *Driver) Dispatch(ctx context.Context, message queue.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	consumer, err := driver.queue(message.Queue)

	if err != nil {
		return err
	}

	message.Attempts = 0
	body, err := json.Marshal(message)

	if err != nil {
		return fmt.Errorf("marshal job message: %w", err)
	}

	return driver.publish(ctx, driver.config.Exchange, consumer.RoutingKey, publishing(message.ID, body, 1))
}

// publish pairs a mandatory return with its confirmation. A canceled wait stays
// pending until the next caller drains it, preserving correlation without
// changing wire identities. No lifecycle mutex is held during broker I/O.
func (driver *Driver) publish(ctx context.Context, exchange, routingKey string, message amqp091.Publishing) error {
	select {
	case driver.publishGate <- struct{}{}:
		defer func() { <-driver.publishGate }()
	case <-ctx.Done():
		return ctx.Err()
	}

	if driver.pending != nil {
		if _, err := driver.pending.WaitContext(ctx); err != nil {
			return err
		}

		driver.drainReturn()
		driver.pending = nil
	}

	confirmation, err := driver.send(ctx, exchange, routingKey, message)

	if err != nil {
		return err
	}

	driver.pending = confirmation
	acked, err := confirmation.WaitContext(ctx)

	if err != nil {
		return err
	}

	driver.pending = nil
	returned := driver.drainReturn()

	if !acked || returned {
		return ErrPublishNotConfirmed
	}

	return nil
}

// drainReturn consumes the outstanding publication's basic.return, if any.
// RabbitMQ sends it before basic.ack; the SDK dispatches returns synchronously
// before completing deferred confirmations, so no extra timing wait is needed.
func (driver *Driver) drainReturn() bool {
	select {
	case _, open := <-driver.returns:
		return open
	default:
		return false
	}
}

// send writes one mandatory publication while publishGate is held. Context
// cancellation interrupts an owned socket during a blocked write; confirmation
// waiting occurs separately so a canceled wait need not destroy the connection.
func (driver *Driver) send(ctx context.Context, exchange, routingKey string, message amqp091.Publishing) (*amqp091.DeferredConfirmation, error) {
	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()

		return nil, ErrDriverClosed
	}

	if driver.publisher == nil {
		driver.mu.Unlock()

		return nil, ErrNotStarted
	}

	publisher := driver.publisher
	abort := driver.abort
	driver.mu.Unlock()

	var confirmation *amqp091.DeferredConfirmation
	err := amqpconn.Run(ctx, abort, func() error {
		var err error
		confirmation, err = publisher.PublishWithDeferredConfirmWithContext(ctx, exchange, routingKey, true, false, message)

		return err
	})

	if err != nil {
		return nil, fmt.Errorf("publish AMQP job: %w", err)
	}

	return confirmation, nil
}
