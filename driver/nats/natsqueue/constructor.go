package natsqueue

import (
	"fmt"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/nats/internal/natsconfig"
)

// New creates a JetStream driver with the required stream and the merged
// [Options] layers, whose Queues topology is required. The topology is
// validated and copied without dialing; the Options URLs, delivery policy and
// native connection options are checked and defaulted as documented on
// [Options]. Start later owns connection acquisition and runs the native option
// functions. Invalid settings, including missing Queues, return an error
// wrapping [ErrInvalidConfig].
//
// Example:
//
//	driver, err := natsqueue.New("JOBS", {
//		Queues: {
//			Queues: {
//				"emails": {Subject: "jobs.emails", Durable: "emails"},
//			},
//			AckWait: time.Minute,
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func New(stream string, layers ...Options) (*Driver, error) {
	config := settings{
		Options: options.Merge(layers),
		Stream:  stream,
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
