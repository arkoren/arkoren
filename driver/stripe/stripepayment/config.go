package stripepayment

import (
	"net/http"
	"time"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). The supplied client and transport remain caller-owned.
//
// Example:
//
//	backend, err := stripepayment.New("sk_test_example", {
//		HTTPClient: &http.Client{
//			Timeout: 10 * time.Second,
//		},
//	})
//	if err != nil { return err }
//	_ = backend.Client()
type Options struct {
	// HTTPClient is borrowed and copied without modifying it. Nil, the default,
	// selects a client with a 30 second timeout. A zero timeout on the supplied
	// client becomes 30 seconds on the driver's copy, and a negative timeout
	// makes New fail with payment.ErrInvalidRequest, so no value removes the
	// request bound. The copy refuses redirects regardless of the supplied
	// CheckRedirect policy and suppresses standard HTTP mutation replays without
	// modifying the client or its transport. Custom transports must not
	// implement their own mutation retry loop.
	//
	// Example:
	//
	//	options := stripepayment.Options{
	//		HTTPClient: &http.Client{
	//			Timeout: 5 * time.Second,
	//		},
	//	}
	//	_ = options
	HTTPClient *http.Client
}

// defaultTimeout bounds requests even when an injected client has no timeout.
const defaultTimeout = 30 * time.Second
