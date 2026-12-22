package push

import (
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// DefaultTTL is the Sender's initial retention period, applied only at the
// facade boundary. Raw drivers must not substitute it for SendConfig.TTL zero.
//
// Example:
//
//	sender := push.New(driver, {
//		TTL: push.DefaultTTL,
//	})
//	_ = sender
const DefaultTTL = 24 * time.Hour

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	sender := push.New(driver, {
//		TTL: time.Hour,
//	})
//	_ = sender.Driver()
type Options struct {
	// Events selects best-effort, in-process submission notifications. Nil, the
	// default, disables them. Listeners cannot change Send's result;
	// notifications never establish delivery or display on a device.
	Events *event.Bus

	// Telemetry selects a shared observability service. Nil follows
	// [telemetry.Default] on every call, including later default changes.
	Telemetry *telemetry.Telemetry

	// TTL is the Sender's default retention. Zero selects [DefaultTTL], a
	// positive duration sets retention, and a negative duration disables
	// provider storage by default. Drivers may reject unsupported policies.
	TTL time.Duration
}

// SendConfig is the fully resolved raw-driver configuration. Its zero value
// means explicit no-store; defaults are exclusively a Sender responsibility.
//
// Example:
//
//	_, err := driver.Send(ctx, message, push.SendConfig{TTL: time.Hour})
//	if err != nil { return err }
type SendConfig struct {
	// TTL is requested retention as a nonnegative duration. Zero requests no
	// storage; a negative raw value is invalid. Drivers never apply defaults
	// and must not silently increase retention. Provider bounds and precision
	// constraints belong in the driver, not in shared message validation.
	//
	// Example:
	//
	//	_, err := driver.Send(ctx, message, push.SendConfig{TTL: 0})
	//	if err != nil { return err }
	TTL time.Duration
}

// SendOptions varies one [Sender.Send] call. When several literals are given,
// each non-zero field of a later one replaces the earlier value.
//
// Example:
//
//	_, err := sender.Send(ctx, message, {
//		TTL: -1,
//	})
//	if err != nil { return err }
type SendOptions struct {
	// TTL selects retention for this call. Zero or omission inherits the
	// Sender's configured default, positive overrides it, and negative requests
	// no-store. No global maximum or precision limit is imposed here; a driver
	// may reject a policy it cannot represent safely.
	TTL time.Duration
}

// resolveTTL converts construction or per-call policy to raw retention.
// A zero policy inherits fallback; negative values become explicit no-store.
func resolveTTL(ttl, fallback time.Duration) time.Duration {
	if ttl == 0 {
		return fallback
	}

	if ttl < 0 {
		return 0
	}

	return ttl
}
