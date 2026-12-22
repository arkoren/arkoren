package broker

import (
	"context"
	"sync"
	"time"

	"github.com/eclipse/paho.golang/autopaho"
	"github.com/eclipse/paho.golang/paho"
)

// HandlePublish is a paho OnPublishReceived callback that routes
// incoming MQTT messages to registered handlers. Callers using
// [NewFrom] must include this method in the paho
// ClientConfig.OnPublishReceived slice so that subscribed handlers
// receive messages.
//
// It returns true, nil after all admitted matching callbacks finish. With Paho's
// default automatic acknowledgements, QoS 1 acknowledgement follows callback
// completion; a native manager with manual acknowledgements retains that policy.
// Errors and recovered panics do not request broker retries. A full 1024-delivery
// limit blocks admission, so slow callbacks backpressure the native receive loop.
// Stop closes admission but does not forcibly cancel callbacks already admitted.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil)
//	config.ClientConfig.OnPublishReceived = append(config.ClientConfig.OnPublishReceived, driver.HandlePublish)
//	// Create config's native manager, then attach it with driver.SetClient.
func (driver *Driver) HandlePublish(pr paho.PublishReceived) (bool, error) {
	driver.route(pr.Packet)

	return true, nil
}

// HandleConnectionUp schedules restoration of active subscriptions after every
// connection, including reconnections. It returns without waiting for broker
// acknowledgements, as autopaho requires. New installs this hook automatically;
// NewFrom callers must install it before constructing the native manager. Stop
// prevents further restoration and waits for admitted restoration work until its
// context ends. Failed restoration is logged, not retried on the same connection.
//
// Example:
//
//	driver := mqttbroadcast.NewFrom(nil)
//	config := autopaho.ClientConfig{
//		OnConnectionUp: driver.HandleConnectionUp,
//	}
//	_ = config // Also wire HandlePublish and ServerUrls before NewConnection.
func (driver *Driver) HandleConnectionUp(manager *autopaho.ConnectionManager, _ *paho.Connack) {
	if !driver.admitWork(1) {
		return
	}

	go func() {
		defer driver.work.Done()

		driver.resubscribe(manager)
	}()
}

// resubscribe restores a snapshot while holding the subscription transition
// lock. An older restoration therefore cannot recreate a removed subscription.
// The timeout bounds Paho's acknowledgement wait, not arbitrary native I/O.
func (driver *Driver) resubscribe(manager *autopaho.ConnectionManager) {
	driver.subscriptionGate <- struct{}{}
	defer func() {
		<-driver.subscriptionGate
	}()

	if err := driver.open(); err != nil {
		return
	}

	driver.mu.RLock()
	options := make([]paho.SubscribeOptions, 0, len(driver.subscriptions))

	for topic := range driver.subscriptions {
		options = append(options, paho.SubscribeOptions{
			Topic: topic,
			QoS:   driver.qos,
		})
	}

	driver.mu.RUnlock()

	if len(options) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if _, err := manager.Subscribe(ctx, &paho.Subscribe{
		Subscriptions: options,
	}); err != nil {
		driver.logger.ErrorContext(ctx, "resubscribe after MQTT reconnect", "error", err)
	}
}

// route delivers an incoming MQTT message to all matching
// handlers based on topic pattern matching. This implements
// fan-out behavior where multiple handlers can receive the
// same message if they subscribed to matching patterns.
//
// Callbacks run concurrently with panic recovery, but this call waits for every
// admitted callback. Semaphore saturation backpressures dispatch and the native
// receive loop; it is not an asynchronous buffer or a drop policy.
func (driver *Driver) route(pb *paho.Publish) {
	handlers := driver.matchingHandlers(pb.Topic)

	if !driver.admitWork(len(handlers)) {
		return
	}

	driver.startRoutes(handlers, pb.Topic, pb.Payload)
}

// matchingHandlers snapshots handlers whose subscription patterns match topic.
// Callbacks run outside the map lock and receive the concrete publication topic,
// not the matching pattern, so envelope identity checks cannot use wildcards.
func (driver *Driver) matchingHandlers(topic string) []topicHandler {
	driver.mu.RLock()
	defer driver.mu.RUnlock()

	var matched []topicHandler

	for pattern, handlers := range driver.handlers {
		if matchTopic(pattern, topic) {
			matched = appendMQTTHandlers(matched, handlers)
		}
	}

	return matched
}

// appendMQTTHandlers adds every handler in source to destination without invoking
// it. The caller holds the handler-map read lock while constructing its snapshot.
func appendMQTTHandlers(destination []topicHandler, source map[string]topicHandler) []topicHandler {
	for _, handler := range source {
		destination = append(destination, handler)
	}

	return destination
}

// admitWork counts deliveries or reconnect tasks before Stop begins waiting.
// Admission and closure share lifecycle so no Add can race shutdown's Wait.
func (driver *Driver) admitWork(count int) bool {
	driver.lifecycle.Lock()
	defer driver.lifecycle.Unlock()

	if driver.closed {
		return false
	}

	driver.work.Add(count)

	return true
}

// startRoutes invokes each handler concurrently and waits for all of them. Every
// callback receives the actual topic and shared read-only payload under the same
// bounded admission policy, including callbacks registered through raw Subscribe.
func (driver *Driver) startRoutes(handlers []topicHandler, topic string, payload []byte) {
	var group sync.WaitGroup

	for _, handler := range handlers {
		driver.sem <- struct{}{}

		group.Go(func() {
			driver.routeDelivery(handler, topic, payload)
		})
	}

	group.Wait()
}

// routeDelivery passes transport identity and bytes to one admitted callback.
// It releases the route slot even if the callback panics; panic isolation remains
// per callback so a failing raw subscriber cannot stop an envelope consumer.
func (driver *Driver) routeDelivery(handler topicHandler, topic string, payload []byte) {
	defer driver.routeDone()
	defer driver.recoverRoutePanic()

	handler(topic, payload)
}

// routeDone releases one delivery slot and completes its previously admitted
// work count. Every routed callback defers it, including callbacks that panic.
func (driver *Driver) routeDone() {
	<-driver.sem
	driver.work.Done()
}

// recoverRoutePanic logs a recovered routed handler panic.
func (driver *Driver) recoverRoutePanic() {
	if recovered := recover(); recovered != nil {
		driver.logError("event handler panicked", "error", recovered)
	}
}
