package rabbitmqbroadcast

import (
	"context"
	"encoding/json/v2"
	"errors"

	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// amqpExchange returns the configured exchange or the default exchange.
func amqpExchange(config Options) string {
	if config.Exchange == "" {
		return DefaultAMQPExchange
	}

	return config.Exchange
}

// openPublisherChannel opens a channel and declares the event exchange.
func openPublisherChannel(conn *amqp091.Connection, exchange string) (*amqp091.Channel, error) {
	pubCh, err := conn.Channel()

	if err != nil {
		return nil, err
	}

	// Confirm mode makes Publish report whether the broker accepted the message.
	if err := pubCh.Confirm(false); err != nil {
		// Preserve the confirmation setup failure while releasing the channel.
		_ = pubCh.Close()

		return nil, err
	}

	if err := declareAMQPExchange(pubCh, exchange); err != nil {
		// Close is best-effort: the connection is being abandoned due to
		// the exchange declaration failure above.
		_ = pubCh.Close()

		return nil, err
	}

	return pubCh, nil
}

// declareAMQPExchange declares the durable topic exchange used for events.
func declareAMQPExchange(channel *amqp091.Channel, exchange string) error {
	return channel.ExchangeDeclare(exchange, "topic", true, false, false, false, nil)
}

// Publish JSON-encodes the complete broadcast envelope and waits for broker
// confirmation. It does not require a subscriber: no active binding is a valid
// fan-out outcome, unlike a work-queue dispatch. Cancellation can leave broker
// acceptance unknown. Subscriber processing and persistence are not confirmed.
//
// Example:
//
//	err := driver.Publish(ctx, broadcast.Message{Name: "orders.created", Payload: []byte(`{}`)})
//	if err != nil {
//		return err
//	}
func (driver *Driver) Publish(ctx context.Context, message broadcast.Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := broadcast.ValidateName(message.Name); err != nil {
		return err
	}

	payload, err := json.Marshal(message)

	if err != nil {
		return err
	}

	select {
	case driver.publishGate <- struct{}{}:
		defer func() { <-driver.publishGate }()
	case <-ctx.Done():
		return ctx.Err()
	}

	if _, err := driver.connection(); err != nil {
		return err
	}

	err = driver.publish(ctx, message.Name, payload)

	if err == nil {
		return nil
	}

	return driver.reopenAndPublish(ctx, message.Name, payload, err)
}

// publish sends payload through the current publisher channel and waits for
// the broker's confirmation.
func (driver *Driver) publish(ctx context.Context, event string, payload []byte) error {
	var confirmation *amqp091.DeferredConfirmation
	err := amqpconn.Run(ctx, driver.abort, func() error {
		var err error
		confirmation, err = driver.pubCh.PublishWithDeferredConfirmWithContext(
			ctx, driver.exchange, event, false, false, eventPublishing(payload),
		)

		return err
	})

	if err != nil {
		return err
	}

	acked, err := confirmation.WaitContext(ctx)

	if err != nil {
		return err
	}

	if !acked {
		return errors.New("AMQP broker rejected the message")
	}

	return nil
}

// eventPublishing creates an AMQP event payload.
func eventPublishing(payload []byte) amqp091.Publishing {
	return amqp091.Publishing{
		ContentType: "application/json",
		Body:        payload,
	}
}

// reopenAndPublish replaces the failed publisher channel and retries the event.
func (driver *Driver) reopenAndPublish(
	ctx context.Context,
	event string,
	payload []byte,
	publishErr error,
) error {
	// A canceled context is not a channel failure; reopening would only
	// leak another channel.
	if ctx.Err() != nil {
		return publishErr
	}

	var channel *amqp091.Channel
	err := amqpconn.Run(ctx, driver.abort, func() error {
		var err error
		channel, err = openPublisherChannel(driver.conn, driver.exchange)

		return err
	})

	if err != nil {
		return errors.Join(publishErr, err)
	}

	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()
		_ = channel.Close() // Stop won the race with publisher replacement.

		return ErrNotStarted
	}

	previous := driver.pubCh
	driver.pubCh = channel
	driver.mu.Unlock()

	// The failed channel is being replaced; closing it is best-effort cleanup.
	_ = amqpconn.Run(ctx, driver.abort, previous.Close)

	return driver.publish(ctx, event, payload)
}
