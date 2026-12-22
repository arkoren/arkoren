package paypalwebhook

import (
	"net/http"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]), so a later literal cannot switch an earlier {Live: true}
// back to the sandbox. HTTP transports remain shared, caller-owned objects.
//
// Example:
//
//	source, err := paypalwebhook.New("id", "secret", "hook", {
//		Live: true,
//	})
//	if err != nil {
//		return err
//	}
//	_ = source
type Options struct {
	// Live selects PayPal's production API origin. The zero value, false, is the
	// sandbox. It changes only the fixed API origin, not the provider's account
	// permissions, and payment drivers and webhook sources choose their environment independently.
	//
	// Example:
	//
	//	options := paypalwebhook.Options{
	//		Live: true,
	//	}
	//	_ = options
	Live bool

	// HTTPClient borrows a transport for remote verification and OAuth, with its jar and timeout. New copies the client, forbids
	// redirects and replaces a zero or negative timeout with thirty seconds, so
	// no client can remove the request bound. Nil selects a fresh client with
	// that timeout. The package never closes the transport.
	//
	// Example:
	//
	//	options := paypalwebhook.Options{
	//		HTTPClient: &http.Client{
	//			Timeout: time.Second,
	//		},
	//	}
	//	_ = options
	HTTPClient *http.Client
}
