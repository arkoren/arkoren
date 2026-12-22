package broker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strconv"
	"sync"
	"time"

	"arkoren.dev/core/service/broadcast"
	"github.com/eclipse/paho.golang/paho"
)

// Consume receives envelopes through a broad MQTT subscription. Before invoking
// handler, it requires a valid concrete name whose dot-to-slash conversion
// exactly equals the actual MQTT topic; malformed and mismatched envelopes are
// silently dropped. This preserves broker topic ACLs, not payload authenticity.
// It returns the context error after cancellation and releases its subscription.
// A pre-canceled context performs no registration. Handler errors do not change
// acknowledgement policy; a callback already running must cooperate with ctx.
//
// Example:
//
//	err := driver.Consume(ctx, func(ctx context.Context, message broadcast.Message) error {
//		return process(ctx, message)
//	})
func (driver *Driver) Consume(ctx context.Context, handler broadcast.Handler) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if handler == nil {
		return errors.New("nil broadcast handler")
	}

	unsubscribe, err := driver.subscribe(ctx, "#", func(topic string, payload []byte) {
		var message broadcast.Message

		if json.Unmarshal(payload, &message) != nil || broadcast.ValidateName(message.Name) != nil ||
			topic != convertTopic(message.Name) {
			return
		}

		// Handler failures do not change the existing MQTT acknowledgement policy.
		_ = handler(ctx, message)
	})

	if err != nil {
		return err
	}

	defer func() {
		// Consumption has ended; unsubscription is best-effort cleanup.
		_ = unsubscribe()
	}()

	<-ctx.Done()

	return ctx.Err()
}

// Subscribe registers a handler to receive events with the given
// name or pattern. The event name is converted to MQTT topic
// format where dots become slashes and asterisks become plus
// signs for single-level wildcard matching. Hash symbols remain
// unchanged for multi-level wildcard matching.
//
// Multiple handlers can subscribe to the same topic and all will
// receive messages (fan-out). Each handler is tracked individually
// so unsubscribing one handler does not affect others.
//
// The returned unsubscribe function removes the specific handler
// and unsubscribes from the MQTT broker only when the last handler
// for the topic is removed. It is idempotent and returns the original result on
// repeated calls. Cleanup ignores registration cancellation and has a separate
// ten-second acknowledgement timeout; native writes can outlive that timeout.
// Subscription transitions serialize, including Stop and reconnect restoration.
//
// The callback receives raw bytes without envelope decoding or name validation;
// bytes are shared read-only across matching callbacks and valid only during
// callback execution. Copy before retaining or mutating them. Use Driver.Consume
// with a core consumer for validated envelopes. An already canceled ctx installs
// nothing, even when the filter has other handlers. Later cancellation alone
// does not remove this registration; call unsubscribe or Stop.
//
// Example:
//
//	unsubscribe, err := driver.Subscribe(ctx, "sensors.#", func(payload []byte) {
//		processRaw(payload)
//	})
//	if err != nil {
//		return err
//	}
//	// Keep the handler registered while notifications are needed.
//	return unsubscribe()
func (driver *Driver) Subscribe(
	ctx context.Context,
	event string,
	handler rawHandler,
) (func() error, error) {
	return driver.subscribe(ctx, event, func(_ string, payload []byte) {
		handler(payload)
	})
}

// subscribe registers a topic-aware callback using the same subscription and
// handler refcounts as Subscribe. Keeping transport identity here lets Consume
// validate envelopes without changing raw delivery or reconnect behavior.
func (driver *Driver) subscribe(
	ctx context.Context,
	event string,
	handler topicHandler,
) (func() error, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case driver.subscriptionGate <- struct{}{}:
	}

	defer func() {
		<-driver.subscriptionGate
	}()

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if err := driver.open(); err != nil {
		return nil, err
	}

	if err := broadcast.ValidatePattern(event); err != nil {
		return nil, err
	}

	if err := validateQoS(driver.qos); err != nil {
		return nil, err
	}

	topic := convertTopic(event)
	handlerID := strconv.FormatUint(driver.nextID.Add(1), 10)

	if !driver.subscribeHandler(topic, handlerID, handler) {
		return driver.unsubscribeFunc(ctx, topic, handlerID), nil
	}

	if err := driver.subscribeTopic(ctx, topic); err != nil {
		return nil, err
	}

	driver.registerSubscribedHandler(topic, handlerID, handler)

	return driver.unsubscribeFunc(ctx, topic, handlerID), nil
}

// open reports whether the broker remains available for subscriptions.
func (driver *Driver) open() error {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	if driver.closed {
		return errors.New("mqtt broker is closed")
	}

	return nil
}

// subscribeHandler registers a topic-aware callback when topic is already
// subscribed, returning false to avoid a duplicate broker subscription. A true
// result leaves registration to registerSubscribedHandler after broker setup.
func (driver *Driver) subscribeHandler(topic, handlerID string, handler topicHandler) bool {
	driver.mu.Lock()
	defer driver.mu.Unlock()

	if !driver.subscriptions[topic] {
		return true
	}

	// Already subscribed at MQTT level; just append the handler.
	driver.handlersForTopic(topic)[handlerID] = handler

	return false
}

// subscribeTopic performs the first MQTT-level subscription for topic.
func (driver *Driver) subscribeTopic(ctx context.Context, topic string) error {
	client, err := driver.connection()

	if err != nil {
		return err
	}

	// First subscriber for this pattern: subscribe at the MQTT
	// broker level before registering the handler so that on
	// failure the handler is never visible to route().
	_, err = client.Subscribe(ctx, &paho.Subscribe{
		Subscriptions: []paho.SubscribeOptions{
			{
				Topic: topic,
				QoS:   driver.qos,
			},
		},
	})

	return err
}

// registerSubscribedHandler records an acknowledged subscription and callback.
// The caller holds subscriptionGate across the broker request and this mutation;
// route snapshots take only mu and never block waiting for acknowledgements.
func (driver *Driver) registerSubscribedHandler(topic, handlerID string, handler topicHandler) {
	driver.mu.Lock()
	defer driver.mu.Unlock()

	driver.subscriptions[topic] = true
	driver.handlersForTopic(topic)[handlerID] = handler
}

// handlersForTopic returns the mutable callback map for topic, allocating it on
// first registration. The caller must hold the handler-map write lock.
func (driver *Driver) handlersForTopic(topic string) map[string]topicHandler {
	if driver.handlers[topic] == nil {
		driver.handlers[topic] = make(map[string]topicHandler)
	}

	return driver.handlers[topic]
}

// unsubscribeFunc returns an idempotent release of one registration. The final
// removal and broker request share the subscription transition lock so an older
// UNSUBSCRIBE cannot erase a replacement subscription. Repeated calls return the
// original result without touching newer registrations.
func (driver *Driver) unsubscribeFunc(
	ctx context.Context,
	topic string,
	handlerID string,
) func() error {
	return sync.OnceValue(func() error {
		driver.subscriptionGate <- struct{}{}
		defer func() {
			<-driver.subscriptionGate
		}()

		driver.mu.Lock()

		if _, registered := driver.handlers[topic][handlerID]; !registered {
			driver.mu.Unlock()

			return nil
		}

		delete(driver.handlers[topic], handlerID)
		shouldUnsubscribe := len(driver.handlers[topic]) == 0

		if shouldUnsubscribe {
			delete(driver.handlers, topic)
			delete(driver.subscriptions, topic)
		}

		driver.mu.Unlock()

		if shouldUnsubscribe {
			return driver.unsubscribeTopics(ctx, []string{topic})
		}

		return nil
	})
}

// unsubscribeTopics attempts cleanup independently of the registration or Stop
// context's cancellation, retaining its values. The fresh timeout bounds Paho's
// acknowledgement wait; a native socket write can still outlive that timeout.
func (driver *Driver) unsubscribeTopics(ctx context.Context, topics []string) error {
	if len(topics) == 0 {
		return nil
	}

	driver.lifecycle.Lock()
	client := driver.client
	driver.lifecycle.Unlock()

	if client == nil {
		return ErrNotStarted
	}

	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	_, err := client.Unsubscribe(cleanup, &paho.Unsubscribe{Topics: topics})

	return err
}
