package gate

import "arkoren.dev/core/event"

// Options configures [New]. Several literals merge as described for
// [options.Merge]: a later non-zero field replaces an earlier one. An empty
// literal builds a gate that publishes no events.
//
// Example:
//
//	policy := gate.New({
//		Events: event.New(),
//	})
//	admin := router.New()
//	admin.Use(policy.Require(isAdmin))
type Options struct {
	// Events receives [Denied]. The default, nil, publishes nothing. The bus is
	// a shared service, not copied.
	Events *event.Bus
}
