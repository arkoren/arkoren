package webhook

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/cache"
)

// defaultMaxBodySize is the body limit when [Options.MaxBodySize] is zero.
const defaultMaxBodySize int64 = 1 << 20

// Options configures [Handler]: the bound events and the application's policy.
// Every field is optional except Bindings, which needs at least one entry. When
// several literals are passed, each non-empty field of a later one replaces the
// earlier value whole (see [options.Merge]): a later Bindings or Reject list
// does not extend an earlier one. Join lists first with [slices.Concat] when
// they come from several places.
//
// Options is not generic so it can be written as an elided literal; the
// envelope type is checked when [Handler] is called.
//
// Example:
//
//	handler, err := webhook.Handler(source, {
//		Bindings: {
//			webhook.Handle(InvoicePaid, acceptInvoice),
//		},
//		MaxBodySize: 256 << 10,
//		Reject: {
//			{
//				Status: http.StatusUnauthorized,
//				Errors: {
//					acmewebhook.ErrInvalidSignature,
//				},
//			},
//		},
//	})
//	if err != nil {
//		return err
//	}
//	r.Post("/webhooks/billing", handler)
type Options struct {
	// Bindings lists the events to receive, each built with [Handle] or
	// [Dispatch]. At least one is required, and each event key can appear once:
	// there is no fan-out. Authenticated events that are not bound are
	// acknowledged and ignored. Arks that bind their own handlers export a
	// function returning []Binding, which the application joins with
	// [slices.Concat].
	Bindings []Binding

	// MaxBodySize limits the body to this many bytes; a larger body answers 413
	// [request.ErrBodyTooLarge]. The default, zero, is 1 MiB. An outer bodylimit
	// middleware remains a ceiling: the smaller limit applies. The limit cannot
	// be turned off, so any negative value is invalid.
	MaxBodySize int64

	// Reject maps verifier errors to 4xx statuses, for example a signature
	// failure to 401 and a malformed payload to 400. The first matching entry
	// in list order wins. The default, empty, has no mapping: [ErrRejected]
	// still answers 400 and unclassified verify errors answer 503. The list is
	// copied, but the error values remain shared; do not change their matching
	// behavior after publication.
	Reject []Rejection

	// Deduplicate skips deliveries whose provider event ID was already handled.
	// The zero value, the default, disables deduplication. A half-configured
	// value is invalid. See [Deduplication].
	Deduplicate Deduplication

	// Events publishes [Rejected], [Failed] and [Ignored]. The default, nil,
	// publishes nothing. The bus stays shared: the receiver neither clones it
	// nor owns its listeners' lifecycle, and listeners cannot change receipts.
	Events *event.Bus

	// Label names the receiver in published events, to tell receivers apart. It
	// is a short, low-cardinality diagnostic string chosen by the application,
	// not an identity: it is never part of a deduplication key. The default is
	// empty. It is not validated or redacted, so keep credentials, personal
	// identifiers and provider-controlled values out of it.
	Label string
}

// Rejection maps verifier errors to one 4xx status in [Options.Reject].
//
// Status must be a 4xx. 406 (Mailgun stops retrying), 410 (Standard Webhooks
// disables the endpoint), 408 and 429 (both mean "retry later") are refused, as
// is an entry without errors or with a nil error; [Handler] then returns an
// error wrapping [ErrInvalid].
//
// Example:
//
//	rejection := webhook.Rejection{
//		Status: http.StatusUnauthorized,
//		Errors: {
//			acmewebhook.ErrInvalidSignature,
//		},
//	}
type Rejection struct {
	// Status is the 4xx status answered when the verifier's error matches.
	Status int

	// Errors are the verify errors that select Status: the entry applies when
	// errors.Is matches any of them.
	Errors []error
}

// Deduplication turns on suppression of already handled deliveries in
// [Options.Deduplicate].
//
// Both fields are required together. Namespace is a stable, explicit namespace
// that separates this receiver's IDs from others sharing the cache, such as
// "billing". It is never derived from the route, the provider or a secret, so
// renaming a route is safe and changing the namespace deliberately forgets what
// was seen, allowing duplicates. Its TTL sets how long IDs are remembered; zero
// retains them forever. Deliveries with an empty [Delivery.ID] are never
// suppressed. Names are used literally, not base64 encoded; IDs alone are
// base64url encoded. The namespace defaults to colon joins: set Separator(".")
// explicitly to keep markers written with the former dot default, since no
// fallback or migration occurs. Callers sharing a cache must choose names and
// separators whose resulting keys differ for unrelated deliveries; different
// namespaces do not guarantee isolation.
//
// The ID is checked before decoding and remembered after the handler succeeded
// and before the 200 is written, so a failed handler does not suppress a later
// attempt. This is best effort: a cache error fails open toward handling,
// concurrent deliveries of one ID can both pass the check, and a failure to
// remember is ignored. Handlers must be idempotent. The cache remains shared;
// the receiver does not start or stop it.
//
// Example:
//
//	deduplication := webhook.Deduplication{
//		Cache: store,
//		Namespace: cache.NewNamespace[bool]("webhook.billing", {
//			TTL: 24 * time.Hour,
//		}),
//	}
type Deduplication struct {
	// Cache remembers the handled IDs. It must not be nil.
	Cache *cache.Cache

	// Namespace names and expires the remembered IDs. It must be valid.
	Namespace cache.Namespace[bool]
}

// validateReject reports why status and errs cannot form a [Rejection], or nil
// when they can. Statuses 406 (Mailgun stops retrying), 410 (Standard Webhooks
// disables the endpoint), 408 and 429 (both mean "retry later") are refused
// because providers react to them beyond a plain failure.
func validateReject(status int, errs []error) error {
	switch {
	case status < 400 || status > 499:
		return fmt.Errorf("Reject status %d is not 4xx", status)
	case status == http.StatusNotAcceptable, status == http.StatusGone,
		status == http.StatusRequestTimeout, status == http.StatusTooManyRequests:
		return fmt.Errorf("Reject status %d changes provider retry behavior", status)
	case len(errs) == 0 || slices.Contains(errs, nil):
		return fmt.Errorf("Reject status %d needs at least one non-nil error", status)
	}

	return nil
}

// validate reports the first invalid setting wrapping [ErrInvalid]: a negative
// body limit, an unusable rejection or a half-configured deduplication. Bindings
// are checked against the source's envelope type by [bindEvents].
func (settings Options) validate() error {
	if settings.MaxBodySize < 0 {
		return fmt.Errorf("%w: MaxBodySize %d is negative", ErrInvalid, settings.MaxBodySize)
	}

	for _, rejection := range settings.Reject {
		if err := validateReject(rejection.Status, rejection.Errors); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalid, err)
		}
	}

	deduplicate := settings.Deduplicate

	if reflect.ValueOf(deduplicate).IsZero() {
		return nil
	}

	if deduplicate.Cache == nil {
		return fmt.Errorf("%w: Deduplicate: cache must not be nil", ErrInvalid)
	}

	if err := deduplicate.Namespace.Err(); err != nil {
		return fmt.Errorf("%w: Deduplicate: invalid namespace: %v", ErrInvalid, err)
	}

	return nil
}
