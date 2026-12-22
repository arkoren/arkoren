package natsqueue

import (
	"fmt"
	"maps"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/nats/internal/natsconfig"
)

// New creates a JetStream driver with required stream and queue topology and
// the merged optional [Options] layers. The topology is validated and copied
// without dialing; the Options URLs, delivery policy and native connection
// options are checked and defaulted as documented on [Options]. Start later
// owns connection acquisition and runs the native option functions.
// Invalid settings return an error wrapping [ErrInvalidConfig].
//
// Example:
//
//	driver, err := natsqueue.New("JOBS", queues, {
//		AckWait: time.Minute,
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func New(stream string, queues map[string]Queue, layers ...Options) (*Driver, error) {
	config := settings{
		Options: options.Merge(layers),
		Stream:  stream,
		Queues:  maps.Clone(queues),
	}

	if err := natsconfig.URLs(config.URLs); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}

	config, err := normalizeConfig(config)

	if err != nil {
		return nil, err
	}

	return newDriver(nil, config), nil
}
