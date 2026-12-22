package rabbitmqbroadcast

import (
	"context"
	"fmt"
	"sync"

	"arkoren.dev/core/service/broadcast"
	"arkoren.dev/driver/rabbitmq/internal/amqpconn"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// Subscribe registers a handler to receive events with the given
// name. Each subscription creates its own exclusive, auto-delete
// queue that is bound to the topic exchange with the event name
// as the routing key. Messages are automatically acknowledged.
//
// The handler receives messages in a separate goroutine and will
// continue processing until the context is canceled or the
// returned unsubscribe function is called. The handler receives the complete
// JSON-encoded broadcast.Message, not just its application Payload. No envelope
// validation is performed here; use broadcast.NewConsumer for validated typed
// decoding. A nil handler is programmer misuse when delivery starts.
//
// Setup failure returns a nil unsubscribe function and the error. Unsubscribe
// waits for the current raw callback; it cannot cancel application code blocked
// inside that callback. A borrowed channel-close RPC requires a responsive peer.
//
// Example:
//
//	unsubscribe, err := driver.Subscribe(ctx, "orders.*", func(body []byte) {
//		var envelope broadcast.Message
//		if err := json.Unmarshal(body, &envelope); err != nil {
//			return
//		}
//		_ = envelope.Name
//	})
//	if err != nil {
//		return err
//	}
//	return unsubscribe()
func (driver *Driver) Subscribe(
	ctx context.Context,
	event string,
	handler rawHandler,
) (func() error, error) {
	if err := broadcast.ValidatePattern(event); err != nil {
		return nil, err
	}

	channel, deliveries, err := driver.subscribe(ctx, ctx, event)

	if err != nil {
		return nil, err
	}

	return driver.subscription(channel, deliveries, event, handler), nil
}

// subscribe configures an exclusive subscription under setup cancellation.
// lifetime separately controls SDK consumer cancellation: Consume owns its
// teardown, whereas raw Subscribe retains the caller's context-bound consumer.
func (driver *Driver) subscribe(ctx, lifetime context.Context, event string) (*amqp091.Channel, <-chan amqp091.Delivery, error) {
	conn, err := driver.connection()

	if err != nil {
		return nil, nil, err
	}

	var channel *amqp091.Channel
	var deliveries <-chan amqp091.Delivery
	err = amqpconn.Run(ctx, driver.abort, func() error {
		var err error
		channel, err = conn.Channel()

		if err != nil {
			return err
		}

		queue, err := driver.subscriptionQueue(channel, event)

		if err != nil {
			return err
		}

		deliveries, err = consumeAMQPSubscription(lifetime, channel, queue)

		if err != nil {
			_ = channel.Close() // Preserve the setup error while releasing the unused channel.
		}

		return err
	})

	return channel, deliveries, err
}

// subscriptionQueue declares and binds an exclusive queue for event.
func (driver *Driver) subscriptionQueue(channel *amqp091.Channel, event string) (string, error) {
	queue, err := channel.QueueDeclare("", false, true, true, false, nil)

	if err != nil {
		// Close is best-effort: the channel is being abandoned due to
		// the queue declaration failure above.
		_ = channel.Close()

		return "", err
	}

	if err := channel.QueueBind(queue.Name, event, driver.exchange, false, nil); err != nil {
		// Close is best-effort: the channel is being abandoned due to
		// the queue bind failure above.
		_ = channel.Close()

		return "", err
	}

	return queue.Name, nil
}

// consumeAMQPSubscription starts an auto-acknowledging exclusive consumer.
func consumeAMQPSubscription(
	ctx context.Context,
	channel *amqp091.Channel,
	queue string,
) (<-chan amqp091.Delivery, error) {
	return channel.ConsumeWithContext(ctx, queue, "", true, true, false, false, nil)
}

// subscription starts delivery processing and returns its unsubscribe function.
func (driver *Driver) subscription(
	channel *amqp091.Channel,
	deliveries <-chan amqp091.Delivery,
	event string,
	handler rawHandler,
) func() error {
	var group sync.WaitGroup
	group.Go(func() {
		driver.receive(deliveries, event, handler)
	})

	return func() error {
		defer group.Wait()

		return channel.Close()
	}
}

// receive passes each AMQP delivery to handler.
func (driver *Driver) receive(deliveries <-chan amqp091.Delivery, event string, handler rawHandler) {
	for delivery := range deliveries {
		driver.deliverToHandler(handler, event, delivery.Body)
	}
}

// deliverToHandler invokes handler while recovering and logging panics.
func (driver *Driver) deliverToHandler(handler rawHandler, event string, payload []byte) {
	defer driver.recoverHandlerPanic(event)

	handler(payload)
}

// recoverHandlerPanic logs a recovered AMQP event handler panic.
func (driver *Driver) recoverHandlerPanic(event string) {
	if recovered := recover(); recovered != nil {
		driver.logger.Error("panic in AMQP event handler", "event", event, "panic", fmt.Sprint(recovered)) //nolint:sloglint // AMQP delivery callbacks carry no context
	}
}
