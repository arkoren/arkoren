package link

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/cache"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default named on the field. When [New] receives several literals, each
// non-zero field of a later one replaces the earlier value (see
// [options.Merge]); a field cannot be reset to zero by a later literal. The
// signer keeps its own copy of the query names; the cache and event bus stay
// shared. Formatting an Options value with fmt or slog omits the service
// pointers.
//
// Example:
//
//	signer, err := link.New(ring, {
//		Origin: "https://app.example.com",
//		IgnoreQuery: {
//			"utm_source",
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = signer
type Options struct {
	// Origin is the public HTTP or HTTPS origin of absolute links. The
	// default, empty, creates a relative signer that signs path-and-query values only.
	Origin string

	// IgnoreQuery names query parameters excluded from the signature. They may
	// be added, changed, or removed without invalidating a link. The names
	// "signature" and "expires" are reserved and cannot be listed. The default,
	// none, signs every query parameter. [New] copies the list and rejects an empty name.
	IgnoreQuery []string

	// Events receives [Rejected] from [Middleware] and [Consumed] from the
	// Consume methods. The default, nil, publishes nothing.
	Events *event.Bus

	// Cache records consumed single-use links and lets [Middleware] reject
	// them. It must be shared by every server that verifies the same links.
	// The default, nil, disables [Signer.Consume], which then returns
	// [ErrNoCache].
	Cache *cache.Cache
}
