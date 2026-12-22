package natsbroadcast

import (
	"cmp"
	"fmt"
	"strings"

	"arkoren.dev/core/options"
)

// New creates a NATS driver from the merged [Options] layers. It applies the
// documented defaults for unset fields and validates the connection settings,
// but performs no network I/O: call [Driver.Start] to connect.
// Owned URL and root-CA slices are copied; TLS configurations and loggers stay
// shared. Invalid settings return an error wrapping [ErrInvalidConfig].
//
// Example:
//
//	driver, err := natsbroadcast.New({
//		Prefix: "billing",
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver.Connection()
func New(layers ...Options) (*Driver, error) {
	settings := options.Merge(layers)

	if err := validateConfig(settings); err != nil {
		return nil, err
	}

	connectOptions, err := natsOptions(settings)

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}

	return &Driver{
		urls:           strings.Join(natsURLs(settings.URLs), ","),
		connectOptions: connectOptions,
		owned:          true,
		prefix:         cmp.Or(settings.Prefix, defaultPrefix),
		queueGroup:     settings.QueueGroup,
		logger:         eventLogger(settings.Logger),
	}, nil
}
