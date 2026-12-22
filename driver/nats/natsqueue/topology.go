package natsqueue

import (
	"context"
	"fmt"
	"strings"

	"arkoren.dev/driver/nats/internal/natsconfig"
	"arkoren.dev/driver/nats/natsqueue/internal/topology"
	"github.com/nats-io/nats.go"
)

// prepareJetStream creates the JetStream context and ensures its resources.
func prepareJetStream(ctx context.Context, conn *nats.Conn, config settings) (nats.JetStreamContext, error) {
	jetStream, err := conn.JetStream()

	if err != nil {
		return nil, fmt.Errorf("create JetStream context: %w", err)
	}

	if err := ensureResources(ctx, jetStream, config); err != nil {
		return nil, err
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	return jetStream, nil
}

// normalizeConfig applies defaults and validates JetStream driver settings.
func normalizeConfig(config settings) (settings, error) {
	if !natsconfig.Name(config.Stream) {
		return emptyDriverConfig(), fmt.Errorf("%w: Stream must be a native asset name", ErrInvalidConfig)
	}

	if len(config.Queues) == 0 {
		return emptyDriverConfig(), fmt.Errorf("%w: Queues are required", ErrInvalidConfig)
	}

	config = defaultJetStreamConfig(config)

	return normalizeJetStreamSettings(config)
}

// defaultJetStreamConfig applies URL, batch, and acknowledgement defaults.
func defaultJetStreamConfig(config settings) settings {
	if len(config.URLs) == 0 {
		config.URLs = []string{DefaultNATSURL}
	}

	if config.Batch == 0 {
		config.Batch = 1
	}

	if config.MaxAckPending == 0 {
		config.MaxAckPending = config.Batch
	}

	if config.AckWait == 0 {
		config.AckWait = defaultAckWait
	}

	return config
}

// normalizeJetStreamSettings validates settings before normalizing queues.
func normalizeJetStreamSettings(config settings) (settings, error) {
	if config.Batch < 1 {
		return emptyDriverConfig(), fmt.Errorf("%w: batch must be positive", ErrInvalidConfig)
	}

	if config.MaxAckPending < config.Batch {
		return emptyDriverConfig(), fmt.Errorf("%w: max ack pending must be at least batch", ErrInvalidConfig)
	}

	if config.AckWait < minimumAckWait {
		return emptyDriverConfig(), fmt.Errorf("%w: AckWait must be at least two nanoseconds", ErrInvalidConfig)
	}

	if config.MaxDeliver < 0 {
		return emptyDriverConfig(), fmt.Errorf("%w: MaxDeliver must not be negative", ErrInvalidConfig)
	}

	return normalizeJetStreamQueues(config)
}

// normalizeJetStreamQueues validates and copies configured queues.
func normalizeJetStreamQueues(config settings) (settings, error) {
	queues, err := copyJetStreamQueues(config.Queues)

	if err != nil {
		return emptyDriverConfig(), err
	}

	config.Queues = queues

	if err := validateFailureSubject(config); err != nil {
		return emptyDriverConfig(), err
	}

	return config, nil
}

// queueValidation tracks JetStream subjects and durable names during copying.
type queueValidation struct {
	// subjects records subjects already assigned to a logical queue.
	subjects map[string]struct{}
	// durables records durable names already assigned within the stream.
	durables map[string]struct{}
}

// newQueueValidation allocates duplicate-detection maps for queueCount queues.
func newQueueValidation(queueCount int) queueValidation {
	return queueValidation{
		subjects: make(map[string]struct{}, queueCount),
		durables: make(map[string]struct{}, queueCount),
	}
}

// add validates queue and records its unique subject and durable values.
func (queueValidation *queueValidation) add(name string, jobQueue Queue) error {
	if !validJetStreamQueue(name, jobQueue) {
		return fmt.Errorf("%w: queue name, subject, and durable are required", ErrInvalidConfig)
	}

	if _, ok := queueValidation.subjects[jobQueue.Subject]; ok {
		return fmt.Errorf("%w: duplicate queue subject %q", ErrInvalidConfig, jobQueue.Subject)
	}

	if _, ok := queueValidation.durables[jobQueue.Durable]; ok {
		return fmt.Errorf("%w: duplicate durable consumer %q", ErrInvalidConfig, jobQueue.Durable)
	}

	queueValidation.subjects[jobQueue.Subject] = struct{}{}
	queueValidation.durables[jobQueue.Durable] = struct{}{}

	return nil
}

// validJetStreamQueue reports whether a queue has complete identifiers.
func validJetStreamQueue(name string, jobQueue Queue) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}

	if !natsconfig.Subject(jobQueue.Subject) {
		return false
	}

	return natsconfig.Name(jobQueue.Durable)
}

// validateFailureSubject prevents terminal envelopes from feeding work consumers.
// Work subjects are literal, so equality is the complete overlap check. An empty
// failure destination intentionally selects logging followed by acknowledgement.
func validateFailureSubject(config settings) error {
	if config.FailureSubject == "" {
		return nil
	}

	if !natsconfig.Subject(config.FailureSubject) {
		return fmt.Errorf("%w: FailureSubject must be a literal NATS subject", ErrInvalidConfig)
	}

	for _, jobQueue := range config.Queues {
		if jobQueue.Subject == config.FailureSubject {
			return fmt.Errorf("%w: FailureSubject overlaps a work subject", ErrInvalidConfig)
		}
	}

	return nil
}

// copyJetStreamQueues returns a copy of valid, non-conflicting queues.
func copyJetStreamQueues(source map[string]Queue) (map[string]Queue, error) {
	queues := make(map[string]Queue, len(source))
	validation := newQueueValidation(len(source))

	for name, jobQueue := range source {
		if err := validation.add(name, jobQueue); err != nil {
			return nil, err
		}

		queues[name] = jobQueue
	}

	return queues, nil
}

// emptyDriverConfig returns an intentionally empty configuration after failure.
func emptyDriverConfig() settings {
	return settings{}
}

// ensureResources validates or provisions the configured stream and consumers.
func ensureResources(ctx context.Context, jetStream nats.JetStreamContext, config settings) error {
	return topology.Ensure(ctx, jetStream, topologyConfig(config))
}

// topologyConfig detaches native declarations without moving public Queue types.
func topologyConfig(config settings) topology.Config {
	queues := make(map[string]nats.ConsumerConfig, len(config.Queues))

	for name, jobQueue := range config.Queues {
		queues[name] = topology.Consumer(jobQueue.Durable, jobQueue.Subject, config.AckWait,
			config.MaxDeliver, config.MaxAckPending, config.Batch, fetchWait)
	}

	return topology.Config{Stream: config.Stream, Queues: queues,
		Provision: config.Provision, Missing: ErrResourcesNotProvisioned}
}

// validateStream verifies that stream includes every configured queue subject.
func validateStream(config settings, stream nats.StreamConfig) error {
	return topology.ValidateStream(topologyConfig(config), stream)
}

// validateConsumer verifies that consumer meets this driver's requirements.
func validateConsumer(config settings, jobQueue Queue, consumer nats.ConsumerConfig) error {
	expected := topology.Consumer(jobQueue.Durable, jobQueue.Subject, config.AckWait,
		config.MaxDeliver, config.MaxAckPending, config.Batch, fetchWait)

	return topology.ValidateConsumer(expected, consumer, ErrResourcesNotProvisioned)
}
