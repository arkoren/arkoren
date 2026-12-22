package launchdarklyfeature

import (
	"time"

	ld "github.com/launchdarkly/go-server-sdk/v7"
)

// DefaultStartWait is the initialization wait used when Options.StartWait is
// zero. Negative waits return immediately and require an already-ready source.
//
// Example:
//
//	driver, err := launchdarklyfeature.New("sdk-key", {
//		StartWait: launchdarklyfeature.DefaultStartWait,
//	})
//	_, _ = driver, err
const DefaultStartWait = 5 * time.Second

// Options configures the SDK client that [New] owns. Every field is optional.
// When New receives several literals, each non-zero field of a later one
// replaces the earlier value (see [options.Merge]). The SDK key is a required
// argument of New, never a field, so formatting an Options value prints no
// credential. [NewFrom] takes no options and keeps caller ownership of its
// client.
//
// Example:
//
//	driver, err := launchdarklyfeature.New("sdk-key", {
//		StartWait: time.Second,
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// StartWait bounds how long [Driver.Start] waits for the SDK's first flags.
	// Zero, the default, uses [DefaultStartWait]; a negative value does not wait
	// and fails unless the SDK data source is ready at once. Start closes a
	// client that fails to initialize.
	//
	// Example:
	//
	//	record := launchdarklyfeature.Options{
	//		StartWait: 10 * time.Second,
	//	}
	//	_ = record.StartWait
	StartWait time.Duration

	// SDK adjusts the native SDK configuration, for example to point at a Relay
	// Proxy or change event settings. It is stored by New and runs once on each
	// [Driver.Start], before the client is created; construction never calls it.
	// Native objects and captured state are not cloned. Nil, the default, leaves
	// the SDK defaults.
	//
	// Example:
	//
	//	record := launchdarklyfeature.Options{
	//		SDK: func(config *ld.Config) {
	//			config.Events = ldcomponents.NoEvents()
	//		},
	//	}
	//	_ = record.SDK
	SDK func(*ld.Config)
}
