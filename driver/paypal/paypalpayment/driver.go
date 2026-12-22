package paypalpayment

import (
	"net/http"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/paypal/internal/paypal"
)

// Driver implements all ten payment operations and is safe for concurrent use.
// It owns a cancelable token cache; no constructor or background goroutine does
// I/O. Requests never retry automatically, including authentication failures.
//
// Example:
//
//	backend, err := paypalpayment.New("id", "secret")
//	if err != nil {
//		return err
//	}
//	_ = payment.New(backend)
type Driver struct {
	// client owns credentials and bounded authenticated API dispatch.
	client *paypal.Client
}

// Error contains safe native Code, Issue, DebugID and HTTP Status fields.
// Its message never prints provider body text; errors.As exposes underlying
// transport/decoding causes. Do not log those causes without redaction.
//
// Example:
//
//	var native *paypalpayment.Error
//	if errors.As(err, &native) {
//		_ = native.DebugID
//	}
type Error = paypal.Error

// New validates nonblank client credentials and merges the trailing [Options]
// literals, a later non-zero field replacing an earlier one. It performs no I/O.
// Sandbox is the default; set [Options.Live] for production. HTTP clients are
// copied, not closed, and redirect following is disabled even when injected.
//
// Example:
//
//	backend, err := paypalpayment.New("client-id", "client-secret")
//	if err != nil {
//		return err
//	}
//	_ = payment.New(backend)
func New(clientID, clientSecret string, layers ...Options) (*Driver, error) {
	settings := options.Merge(layers)

	client, err := paypal.New(clientID, clientSecret, paypal.Settings{
		Live:       settings.Live,
		HTTPClient: settings.HTTPClient,
	})

	if err != nil {
		return nil, err
	}

	return &Driver{client: client}, nil
}

// HTTPClient returns the actual HTTP client, not an SDK. Treat it as read-only
// during use; mutating it can race requests or bypass credential protections.
// Example: _ = backend.HTTPClient().Timeout
func (driver *Driver) HTTPClient() *http.Client {
	return driver.client.HTTPClient()
}
