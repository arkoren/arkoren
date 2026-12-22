package webhook

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"arkoren.dev/core/event"
	"arkoren.dev/core/http/request"
	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/foundation/problem"
)

// ErrSkip is returned (or wrapped) by a [VerifyFunc] or an [Event] decoder for
// an authentic delivery that needs no processing, such as an event the
// provider sends for every account. The receiver acknowledges with 200 without
// calling the handler or recording the ID for deduplication. It must only be
// returned after authentication succeeded. From an [AcceptFunc] it has no
// special meaning: the delivery fails with 503 like any other accept error.
//
// Example:
//
//	return webhook.Delivery[Envelope]{}, fmt.Errorf("ping event: %w", webhook.ErrSkip)
var ErrSkip = errors.New("webhook: delivery skipped")

// ErrInvalid is wrapped by errors from [Handler], [Event.Err] and [Source.Err]
// for invalid definitions or settings, such as a nil function, a
// duplicate event binding, or a [Rejection] status that is not allowed.
//
// Example:
//
//	_, err := webhook.Handler(source, {})
//	if errors.Is(err, webhook.ErrInvalid) {
//		return fmt.Errorf("configure at least one webhook event: %w", err)
//	}
var ErrInvalid = errors.New("webhook: invalid configuration")

// ErrRejected is the class of a delivery the receiver refuses with a 4xx
// status. A verifier may return it (or wrap it) for 400; [Options.Reject]
// selects other 4xx statuses. A returned receipt error always matches it with
// errors.Is, whatever the status, and still matches the original cause.
//
// Example:
//
//	failure := webhook.ErrRejected.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrRejected = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/webhook:rejected",
	Title:  "Webhook Rejected",
	Detail: "The webhook delivery is invalid and was rejected.",
	Status: http.StatusBadRequest,
})

// ErrUnavailable is the class of a delivery that could not be processed now
// and answers 503. A returned receipt error always matches it with errors.Is
// and still matches the original cause.
//
// Example:
//
//	failure := webhook.ErrUnavailable.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrUnavailable = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/webhook:unavailable",
	Title:  "Webhook Unavailable",
	Detail: "The webhook delivery could not be processed now. Retry later.",
	Status: http.StatusServiceUnavailable,
})

// Handler returns the receiver for one provider account, ready for router.Post.
// source authenticates requests; layers bind handlers to events and set the
// application's policy. There is no endpoint name: a route is just a route.
//
// Per request it reads the body within the limit, authenticates it with the
// source, finds the handler bound to the delivery's event type, optionally
// skips an already handled event ID, decodes the event, calls the handler, and
// answers 200 with an empty body only if the handler returned nil. See the
// package documentation for the status of every outcome.
//
// It returns an error wrapping [ErrInvalid] for an invalid source, an invalid
// setting, a binding error, a binding whose event decodes another envelope type
// than source, a duplicate binding, or when no event is bound. Nothing else is
// validated lazily at request time. The literals are merged before validation,
// so a later one can replace an invalid earlier field. The handler owns no
// dependency lifecycle; shared dependencies and captures must be safe for
// concurrent requests.
//
// The compiler infers the envelope type from source. It cannot check the
// bindings against it, because [Options] is not generic: elided literals need a
// non-generic type, and Go 1.28 does not infer a generic one from another
// argument. A mismatch is the construction error above.
//
// Example:
//
// With cache imported from arkoren.dev/core/service/cache, store is a
// *cache.Cache. source verifies Envelope values, InvoicePaid decodes the
// invoice event, acceptInvoice handles it, and r is the application's router.
// The namespace's default zero TTL retains deduplication markers without expiry.
//
//	handler, err := webhook.Handler(source, {
//		Bindings: {
//			webhook.Handle(InvoicePaid, acceptInvoice),
//		},
//		Deduplicate: {
//			Cache:     store,
//			Namespace: cache.NewNamespace[bool]("billing"),
//		},
//	})
//	if err != nil {
//		return fmt.Errorf("billing webhook: %w", err)
//	}
//	r.Post("/webhooks/billing", handler)
func Handler[E any](source Source[E], layers ...Options) (router.Handler, error) {
	settings := options.Merge(layers)

	if err := settings.validate(); err != nil {
		return nil, err
	}

	if err := source.Err(); err != nil {
		return nil, err
	}

	if len(settings.Bindings) == 0 {
		return nil, fmt.Errorf("%w: no event is bound", ErrInvalid)
	}

	bindings, err := bindEvents[E](settings.Bindings)

	if err != nil {
		return nil, err
	}

	rejects := slices.Clone(settings.Reject)

	for index := range rejects {
		rejects[index].Errors = slices.Clone(rejects[index].Errors)
	}

	published := &endpoint[E]{
		maxBodySize: cmp.Or(settings.MaxBodySize, defaultMaxBodySize),
		rejects:     rejects,
		seen:        settings.Deduplicate.Cache,
		seenSpace:   settings.Deduplicate.Namespace,
		events:      settings.Events,
		label:       settings.Label,
		bindings:    bindings,
		verify:      source.verify,
	}

	return published.serve, nil
}

// endpoint is a published receiver: completed settings and the source's
// verifier.
type endpoint[E any] struct {
	// maxBodySize is the body limit in bytes.
	maxBodySize int64

	// rejects are the Reject mappings in list order. Each Errors slice is
	// copied by [Handler], so the caller's literals cannot change them.
	rejects []Rejection

	// seen is the deduplication cache. Nil disables deduplication.
	seen *cache.Cache

	// seenSpace supplies the exact namespace and retention policy for IDs.
	seenSpace cache.Namespace[bool]

	// events receives [Rejected], [Failed] and [Ignored]. Nil publishes nothing.
	events *event.Bus

	// label is the optional diagnostics label.
	label string

	// bindings maps a provider event key to its handler.
	bindings map[string]binding[E]

	// verify authenticates requests.
	verify VerifyFunc[E]
}

// errAcknowledged is the internal signal that a delivery is answered with an
// empty 200 without calling its handler: an authentic skip, an event nobody
// bound, or an ID already handled. It never leaves the package.
var errAcknowledged = errors.New("webhook: delivery acknowledged")

// serve handles one request. [endpoint.receive] and its helpers render every
// failure response and return the receipt error for logging; serve only
// answers 200 with an empty body for a handled delivery or an acknowledgement
// without handling.
func (endpoint *endpoint[E]) serve(writer http.ResponseWriter, r *http.Request) error {
	err := endpoint.receive(writer, r)

	if err != nil && !errors.Is(err, errAcknowledged) {
		return err
	}

	writer.WriteHeader(http.StatusOK)

	return nil
}

// receive runs the delivery pipeline: authenticate, find the bound event, then
// accept. It returns nil after a handled delivery, [errAcknowledged] when the
// delivery needs no handling, and a receipt error once a failure response was
// rendered.
func (endpoint *endpoint[E]) receive(writer http.ResponseWriter, r *http.Request) error {
	delivery, err := endpoint.authenticate(writer, r)

	if err != nil {
		return err
	}

	bound, ok := endpoint.bindings[delivery.Type]

	if !ok {
		endpoint.events.Emit(r.Context(), Ignored, IgnoredEvent{
			Label:  endpoint.label,
			Reason: IgnoreReasonUnbound,
		})

		return errAcknowledged
	}

	return endpoint.accept(writer, r, bound, delivery)
}

// authenticate reads the body within the limit and verifies it with the
// source. A failure is answered by [endpoint.bodyFailure] or
// [endpoint.verifyFailure] and returned.
func (endpoint *endpoint[E]) authenticate(writer http.ResponseWriter, r *http.Request) (Delivery[E], error) {
	body, err := request.Bytes(r, {
		MaxSize: endpoint.bodyLimit(r.Context()),
	})

	if err != nil {
		return Delivery[E]{}, endpoint.bodyFailure(writer, r, err)
	}

	delivery, err := endpoint.verify(r, body)

	if err != nil {
		return Delivery[E]{}, endpoint.verifyFailure(writer, r, err)
	}

	return delivery, nil
}

// accept skips a duplicate ID, decodes the delivery with its bound event, calls
// the handler and remembers the ID only after the handler succeeded. A decode
// skip is acknowledged; every other decode or accept error answers 503.
func (endpoint *endpoint[E]) accept(
	writer http.ResponseWriter,
	r *http.Request,
	bound binding[E],
	delivery Delivery[E],
) error {
	ctx := r.Context()
	key := endpoint.seenKey(delivery.ID)

	if endpoint.seenBefore(ctx, key) {
		return errAcknowledged
	}

	accept, err := bound(delivery)

	if errors.Is(err, ErrSkip) {
		return errAcknowledged
	}

	if err != nil {
		return endpoint.unavailable(writer, r, FailureStageDecode, err)
	}

	if err := accept(ctx); err != nil {
		return endpoint.unavailable(writer, r, FailureStageAccept, err)
	}

	endpoint.remember(ctx, key)

	return nil
}

// bodyLimit returns the effective body limit: the configured one, lowered to an
// outer bodylimit middleware's ceiling.
func (endpoint *endpoint[E]) bodyLimit(ctx context.Context) int64 {
	limit := endpoint.maxBodySize

	if ceiling, ok := request.MaxBodySizeFromContext(ctx); ok && ceiling > 0 {
		return min(limit, ceiling)
	}

	return limit
}

// seenKey returns the deduplication key for id, or a zero key when disabled.
// Only IDs are encoded; the explicitly supplied namespace remains literal.
func (endpoint *endpoint[E]) seenKey(id string) cache.Key[bool] {
	if endpoint.seen == nil || id == "" {
		return cache.Key[bool]{}
	}

	encoding := base64.RawURLEncoding

	return endpoint.seenSpace.Key(encoding.EncodeToString([]byte(id)))
}

// seenBefore reports whether key was remembered. A cache error fails open:
// handling a duplicate is better than losing an event.
func (endpoint *endpoint[E]) seenBefore(ctx context.Context, key cache.Key[bool]) bool {
	if key.Err() != nil {
		return false
	}

	seen, err := endpoint.seen.Has(ctx, key)

	return err == nil && seen
}

// remember records key after a successful handler. A failure only risks a
// duplicate, which handlers must tolerate, so it is ignored.
func (endpoint *endpoint[E]) remember(ctx context.Context, key cache.Key[bool]) {
	if key.Err() != nil {
		return
	}

	_, _ = endpoint.seen.Add(ctx, key, true)
}
