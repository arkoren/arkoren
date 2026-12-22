package stripewebhook

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	stripehook "github.com/stripe/stripe-go/v87/webhook"

	"arkoren.dev/core/http/webhook"
	"arkoren.dev/core/options"
)

// Envelope is an authenticated Stripe snapshot event. Data.Object is retained as
// raw JSON until a bound event validates its API version and resource schema.
// No resource is fetched from Stripe. Treat the snapshot as sensitive data.
// CreatedAt retains Stripe's Unix-seconds created field; zero means absent.
//
// Example:
//
//	accept := func(ctx context.Context, delivery webhook.Delivery[stripewebhook.Envelope]) error {
//		_ = delivery.Payload.APIVersion
//		return nil
//	}
//	_ = accept
type Envelope struct {
	// ID is the stable Stripe event identity, not a delivery attempt identity.
	// Example: _ = stripewebhook.Envelope{ID: "evt_example"}
	ID string `json:"id"`
	// Type is the native event key used to select the application's binding.
	// Example: _ = stripewebhook.Envelope{Type: "payment_intent.succeeded"}
	Type string `json:"type"`
	// APIVersion identifies the snapshot schema; bound decoders require an exact match.
	// Example: _ = stripewebhook.Envelope{APIVersion: stripe.APIVersion}
	APIVersion string `json:"api_version"`
	// CreatedAt is provider event time in Unix seconds, not local receipt time.
	// Zero means absent. Its wire member remains Stripe's native created name.
	// Example: _ = stripewebhook.Envelope{CreatedAt: 1700000000}
	CreatedAt int64 `json:"created"`
	// Data contains the raw resource snapshot, owned by this envelope.
	// Example: _ = stripewebhook.Envelope{}.Data.Object
	Data struct {
		// Object is the JSON resource, decoded only for explicitly bound events.
		// Example: _ = stripewebhook.Envelope{}.Data.Object
		Object jsontext.Value `json:"object"`
	} `json:"data"`
	// Object must be "event"; thin notification envelopes are not supported.
	// Example: _ = stripewebhook.Envelope{Object: "event"}
	Object string `json:"object"`
}

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]).
//
// Example:
//
//	_, err := stripewebhook.New("whsec_example", {
//		Tolerance: time.Minute,
//	})
//	if err != nil { return err }
type Options struct {
	// Tolerance is the maximum signature age. Zero, the default, selects
	// Stripe's five minutes and never disables the freshness check; a negative
	// value makes New fail with webhook.ErrInvalid. It does not alter time.
	//
	// Example:
	//
	//	options := stripewebhook.Options{
	//		Tolerance: 2 * time.Minute,
	//	}
	//	_ = options
	Tolerance time.Duration
}

// ErrInvalidSignature marks a missing, invalid, or stale Stripe signature.
// Source errors also wrap webhook.ErrRejected; no signature or secret is echoed.
// The SDK's constant signature-error sentinel is retained for errors.Is.
//
// Example:
//
//	if errors.Is(err, stripewebhook.ErrInvalidSignature) {
//		// Reject the unauthenticated request; do not retry local processing.
//	}
var ErrInvalidSignature = errors.New("stripe webhook: invalid signature")

// errEnvelope marks malformed authenticated envelopes without exposing JSON.
var errEnvelope = errors.New("stripe webhook: invalid snapshot envelope")

// defaultTolerance matches Stripe's default five-minute freshness window.
const defaultTolerance = 300 * time.Second

// New validates the endpoint signing secret and returns an independent source.
// It performs no network I/O and requires no payment API key. Verification uses
// the exact received body before json/v2 snapshot parsing. Application bindings,
// deduplication, body limits, queues, and routing belong to core webhook.Handler.
// The trailing [Options] literals are merged, a later non-zero field replacing
// an earlier one; the tolerance is validated after the secret.
//
// Example:
//
//	source, err := stripewebhook.New("whsec_example")
//	if err != nil { return err }
//	_ = source.Err()
func New(secret string, layers ...Options) (webhook.Source[Envelope], error) {
	if !strings.HasPrefix(secret, "whsec_") || len(secret) <= len("whsec_") {
		return webhook.Source[Envelope]{}, fmt.Errorf("%w: stripe signing secret", webhook.ErrInvalid)
	}

	if strings.ContainsFunc(secret, func(character rune) bool {
		return unicode.IsSpace(character) || unicode.IsControl(character)
	}) {
		return webhook.Source[Envelope]{}, fmt.Errorf("%w: stripe signing secret", webhook.ErrInvalid)
	}

	settings := options.Merge(layers)

	if settings.Tolerance < 0 {
		return webhook.Source[Envelope]{}, fmt.Errorf("%w: stripe signature tolerance", webhook.ErrInvalid)
	}

	tolerance := cmp.Or(settings.Tolerance, defaultTolerance)
	verify := func(request *http.Request, body []byte) (webhook.Delivery[Envelope], error) {
		err := stripehook.ValidatePayloadWithTolerance(body, request.Header.Get("Stripe-Signature"), secret, tolerance)

		if err != nil {
			return webhook.Delivery[Envelope]{}, fmt.Errorf("%w: %w: %w", webhook.ErrRejected, ErrInvalidSignature, err)
		}

		return parseEnvelope(body)
	}

	return webhook.NewSource(verify), nil
}

// parseEnvelope runs only after authentication and intentionally does not check
// APIVersion. Unbound native events must remain acknowledgeable across versions.
func parseEnvelope(body []byte) (webhook.Delivery[Envelope], error) {
	var envelope Envelope

	if err := json.Unmarshal(body, &envelope); err != nil {
		return webhook.Delivery[Envelope]{}, errEnvelope
	}

	if envelope.ID == "" || envelope.Type == "" || envelope.Object != "event" {
		return webhook.Delivery[Envelope]{}, errEnvelope
	}

	return webhook.Delivery[Envelope]{ID: envelope.ID, Type: envelope.Type, Payload: envelope}, nil
}
