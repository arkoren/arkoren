package rabbitmqqueue

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"arkoren.dev/core/service/queue"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// openConsumer owns setup until a complete delivery stream is available.
// Cancellation interrupts only an owned socket during blocking SDK RPCs;
// after setup, ordinary Consume cancellation closes just its consumer channel.
func (driver *Driver) openConsumer(ctx context.Context, name string) (*amqp091.Channel, <-chan amqp091.Delivery, error) {
	consumer, err := driver.queue(name)

	if err != nil {
		return nil, nil, err
	}

	driver.mu.Lock()
	abort := driver.abort
	driver.mu.Unlock()

	var channel *amqp091.Channel
	var deliveries <-chan amqp091.Delivery
	err = amqpconn.Run(ctx, abort, func() error {
		var err error
		channel, err = driver.consumerChannel()

		if err != nil {
			return err
		}

		deliveries, err = driver.consumerDeliveries(ctx, channel, consumer)

		if err != nil {
			_ = channel.Close() // Preserve the setup failure while releasing the unused channel.
		}

		return err
	})

	return channel, deliveries, err
}

// consumerDeliveries configures quality of service and starts delivery.
func (driver *Driver) consumerDeliveries(
	ctx context.Context,
	channel *amqp091.Channel,
	consumer Queue,
) (<-chan amqp091.Delivery, error) {
	if err := channel.Qos(driver.config.Prefetch, 0, false); err != nil {
		return nil, fmt.Errorf("set AMQP job QoS: %w", err)
	}

	// Cancellation is owned by consumeDeliveries. The SDK's context-triggered
	// consumer cancel can race Channel.Close and deadlock its cleanup.
	deliveries, err := channel.ConsumeWithContext(context.WithoutCancel(ctx), consumer.Name, "", false, false, false, false, nil)

	if err != nil {
		return nil, fmt.Errorf("consume AMQP job queue: %w", err)
	}

	return deliveries, nil
}

// consumeDeliveries dispatches messages until the delivery channel closes.
func (driver *Driver) consumeDeliveries(
	ctx context.Context,
	consumer string,
	deliveries <-chan amqp091.Delivery,
	handler queue.DeliveryHandler,
) error {
	for {
		received, err := receiveDelivery(ctx, deliveries)

		if err != nil {
			return err
		}

		if err := driver.handle(ctx, consumer, received, handler); err != nil {
			return err
		}
	}
}

// receiveDelivery owns the cancelable SDK-stream boundary. A closed stream is
// a transport failure unless cancellation already supplies the caller's reason.
func receiveDelivery(ctx context.Context, deliveries <-chan amqp091.Delivery) (amqp091.Delivery, error) {
	select {
	case <-ctx.Done():
		return amqp091.Delivery{}, ctx.Err()
	case received, open := <-deliveries:
		if !open {
			return amqp091.Delivery{}, cmp.Or(ctx.Err(), errors.New("AMQP job delivery channel closed"))
		}

		return received, nil
	}
}

// handle converts and delivers one AMQP message to handler.
func (driver *Driver) handle(ctx context.Context, queueName string, received amqp091.Delivery, handler queue.DeliveryHandler) error {
	message, err := deliveryMessage(queueName, received)
	delivery := &delivery{
		driver:   driver,
		received: received,
		message:  message,
	}

	if err != nil {
		delivery.message.ID = received.MessageId

		return delivery.Fail(ctx, err)
	}

	if err := handler(ctx, delivery); err != nil {
		driver.logger.ErrorContext(ctx, "AMQP job delivery handler failed", "error", err, "queue", queueName, "job_id", message.ID)

		return err
	}

	return nil
}

// queue returns the configured broker topology for name.
func (driver *Driver) queue(name string) (Queue, error) {
	consumer, ok := driver.config.Queues[name]

	if !ok {
		return Queue{}, fmt.Errorf("%w: %s", ErrUnknownQueue, name)
	}

	return consumer, nil
}

// consumerChannel opens a consumer channel unless the driver is closed.
func (driver *Driver) consumerChannel() (*amqp091.Channel, error) {
	driver.mu.Lock()

	if driver.closed {
		driver.mu.Unlock()

		return nil, ErrDriverClosed
	}

	if driver.publisher == nil {
		driver.mu.Unlock()

		return nil, ErrNotStarted
	}

	connection := driver.connection
	driver.mu.Unlock()

	channel, err := connection.Channel()

	if err != nil {
		return nil, fmt.Errorf("open AMQP consumer channel: %w", err)
	}

	return channel, nil
}
