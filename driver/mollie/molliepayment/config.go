package molliepayment

import "net/http"

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]), so a later literal cannot clear a value an earlier one set.
// HTTP transports remain shared, caller-owned objects.
//
// Example:
//
//	backend, err := molliepayment.New("test_example", {
//		WebhookURL: "https://shop.example/mollie",
//	})
//	if err != nil {
//		return err
//	}
//	_ = backend
type Options struct {
	// HTTPClient borrows the supplied client's transport, jar and timeout. New
	// copies the client, disables redirects and defaults a zero or negative
	// timeout to thirty seconds, so no client can remove the request bound. Nil
	// selects a fresh client with the thirty-second timeout. The driver never
	// closes the transport; custom transports must not retry mutations or log
	// credentials.
	//
	// Example:
	//
	//	options := molliepayment.Options{
	//		HTTPClient: &http.Client{
	//			Timeout: 10 * time.Second,
	//		},
	//	}
	//	_ = options
	HTTPClient *http.Client

	// WebhookURL is the optional classic callback URL. Empty, the default,
	// disables callbacks; a nonempty value must be absolute HTTPS without
	// credentials or fragments, and New rejects anything else. Mollie must be
	// able to reach it. Callbacks contain unsigned ID hints, never authenticated
	// payment status; see the package security notes.
	//
	// Example:
	//
	//	options := molliepayment.Options{
	//		WebhookURL: "https://shop.example/mollie",
	//	}
	//	_ = options
	WebhookURL string
}
