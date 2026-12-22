package hash

import "arkoren.dev/core/service/telemetry"

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	hasher := hash.New(driver, {
//		Telemetry: metrics,
//	})
//	_ = hasher
type Options struct {
	// Telemetry selects aggregate metrics without traces or events. Nil
	// resolves [telemetry.Default] per call; telemetry.New(nil) explicitly
	// disables metrics. The service is shared, not copied.
	Telemetry *telemetry.Telemetry
}
