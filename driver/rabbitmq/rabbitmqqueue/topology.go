package rabbitmqqueue

import (
	"fmt"
	"math"
	"strings"

	"arkoren.dev/driver/rabbitmq/rabbitmqqueue/internal/topology"
	amqp091 "github.com/rabbitmq/amqp091-go"
)

// normalizeConfig applies defaults and validates durable AMQP topology settings.
func normalizeConfig(config settings) (settings, error) {
	return normalizeTopologyConfig(defaultAMQPConfig(config))
}

// defaultAMQPConfig applies default exchange, prefetch, and retry delay values.
func defaultAMQPConfig(config settings) settings {
	if config.Exchange == "" {
		config.Exchange = DefaultExchange
	}

	if config.Prefetch == 0 {
		config.Prefetch = defaultPrefetch
	}

	if config.RetryDelay == 0 {
		config.RetryDelay = defaultRetryDelay
	}

	return config
}

// normalizeTopologyConfig validates topology settings before queue normalization.
func normalizeTopologyConfig(config settings) (settings, error) {
	if !validAMQPTopology(config) {
		return emptyDriverConfig(), fmt.Errorf("%w: exchange and queues are required", ErrInvalidConfig)
	}

	if config.Prefetch < 1 || config.Prefetch > math.MaxUint16 {
		return emptyDriverConfig(), fmt.Errorf("%w: prefetch must be between 1 and 65535", ErrInvalidConfig)
	}

	return normalizeRetryConfig(config)
}

// validAMQPTopology reports whether exchange and configured queues are present.
func validAMQPTopology(config settings) bool {
	if strings.TrimSpace(config.Exchange) == "" {
		return false
	}

	return len(config.Queues) > 0
}

// normalizeAMQPQueues validates and copies queue configuration.
func normalizeAMQPQueues(config settings) (settings, error) {
	queues, err := copyAMQPQueues(config.Queues)

	if err != nil {
		return emptyDriverConfig(), err
	}

	config.Queues = queues

	for _, consumer := range queues {
		if consumer.Name == config.FailureQueue {
			return emptyDriverConfig(), fmt.Errorf("%w: failure queue must not be a work queue", ErrInvalidConfig)
		}
	}

	return config, nil
}

// copyAMQPQueues returns an independent copy of valid queue configuration.
func copyAMQPQueues(source map[string]Queue) (map[string]Queue, error) {
	queues := make(map[string]Queue, len(source))
	names := make(map[string]bool, len(source))
	keys := make(map[string]bool, len(source))

	for logical, consumer := range source {
		if !validAMQPQueue(logical, consumer) {
			return nil, fmt.Errorf("%w: logical queue, queue name, and routing key are required", ErrInvalidConfig)
		}

		if names[consumer.Name] || keys[consumer.RoutingKey] {
			return nil, fmt.Errorf("%w: queue names and routing keys must be unique", ErrInvalidConfig)
		}

		names[consumer.Name] = true
		keys[consumer.RoutingKey] = true
		queues[logical] = consumer
	}

	return queues, nil
}

// validAMQPQueue reports whether every queue identifier is non-blank.
func validAMQPQueue(logical string, consumer Queue) bool {
	if strings.TrimSpace(logical) == "" {
		return false
	}

	if strings.TrimSpace(consumer.Name) == "" {
		return false
	}

	return strings.TrimSpace(consumer.RoutingKey) != ""
}

// emptyDriverConfig returns an intentionally empty configuration after failure.
func emptyDriverConfig() settings {
	return settings{}
}

// declareTopology declares the exchange, queues, and bindings in config.
func declareTopology(channel *amqp091.Channel, config settings) error {
	if err := declareAMQPJobExchange(channel, config.Exchange); err != nil {
		return err
	}

	if err := declareAMQPJobQueues(channel, config); err != nil {
		return err
	}

	return declareAMQPFailureQueue(channel, config.FailureQueue)
}

// declareAMQPJobExchange declares the durable direct job exchange.
func declareAMQPJobExchange(channel *amqp091.Channel, exchange string) error {
	return topology.Exchange(channel, exchange)
}

// declareAMQPJobQueues declares and binds every configured job queue.
func declareAMQPJobQueues(channel *amqp091.Channel, config settings) error {
	for _, consumer := range config.Queues {
		if err := declareAMQPJobQueue(channel, config.Exchange, consumer); err != nil {
			return err
		}
	}

	return nil
}

// declareAMQPJobQueue declares and binds one durable job queue.
func declareAMQPJobQueue(channel *amqp091.Channel, exchange string, consumer Queue) error {
	return topology.Queue(channel, exchange, consumer.Name, consumer.RoutingKey)
}

// declareAMQPFailureQueue declares the optional durable failure queue.
func declareAMQPFailureQueue(channel *amqp091.Channel, failureQueue string) error {
	return topology.Failure(channel, failureQueue)
}
