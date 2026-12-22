package webhook

import (
	"context"
	"fmt"

	"arkoren.dev/core/service/queue"
)

// Binding connects one provider [Event] to what the application does with it.
// Build it with [Handle] or [Dispatch] and list it in [Options.Bindings]; the
// zero Binding is invalid. The first problem found while building a Binding,
// such as an invalid event or a nil function, is kept and reported by
// [Handler] wrapping [ErrInvalid].
//
// A Binding is not generic, so it fits [Options], whose elided literals need a
// non-generic type. It still remembers the envelope type of its event:
// [Handler] rejects a Binding whose event decodes another envelope than its
// source authenticates, at construction rather than at request time.
//
// Example:
//
//	bindings := []webhook.Binding{
//		webhook.Handle(acmewebhook.OrderPaid, acceptOrder),
//	}
//	_ = bindings
type Binding struct {
	// key is the provider event key, empty only for an invalid Binding.
	key string

	// bind is the type-erased [binding] for the event's envelope type. It is
	// nil exactly when err is set or the Binding is the zero value.
	bind any

	// err is the first problem found while building the Binding.
	err error
}

// binding is one bound event with its type erased from the payload: it decodes
// the envelope and returns the accept step, so the receiver can tell a decode
// failure from an accept failure without knowing the payload type.
type binding[E any] func(Delivery[E]) (accept func(context.Context) error, err error)

// Handle binds accept to definition: a delivery whose type is definition's key
// is decoded and passed to accept after authentication. One event has one
// owner, so binding a key twice makes [Handler] fail, and there is no fan-out.
// Events that are not bound are acknowledged and ignored. An invalid event or a
// nil accept is invalid. Decoder and accept functions and their captures
// remain shared, not cloned; they must support concurrent requests.
//
// The compiler infers the envelope type E and the payload type P from the
// event and accept. It cannot check E against the [Source]: Handle returns the
// non-generic [Binding], so [Handler] reports a mismatch when it is called.
//
// Example:
//
//	handler, err := webhook.Handler(source, {
//		Bindings: {
//			webhook.Handle(acmewebhook.InvoicePaid, func(
//				ctx context.Context,
//				delivery webhook.Delivery[acmewebhook.Invoice],
//			) error {
//				return invoices.MarkPaid(ctx, delivery.Payload.ID)
//			}),
//		},
//	})
func Handle[E, P any](definition Event[E, P], accept AcceptFunc[P]) Binding {
	if err := definition.Err(); err != nil {
		return Binding{err: fmt.Errorf("%w: Handle: %w", ErrInvalid, err)}
	}

	if accept == nil {
		return Binding{err: fmt.Errorf("%w: Handle %q: accept must not be nil", ErrInvalid, definition.key)}
	}

	bind := func(delivery Delivery[E]) (func(context.Context) error, error) {
		payload, err := definition.decode(delivery.Payload)

		if err != nil {
			return nil, err
		}

		return func(ctx context.Context) error {
			return accept(ctx, Delivery[P]{ID: delivery.ID, Type: delivery.Type, Payload: payload})
		}, nil
	}

	return Binding{key: definition.key, bind: binding[E](bind)}
}

// Dispatch binds definition to a queue job: the delivery becomes the payload of
// job through dispatcher, and the receiver answers 200 once the queue driver
// accepted the message. Acknowledgement is as durable as that driver.
//
// The job payload is the [Delivery] with its stable JSON tags, so the job keeps
// the provider event ID and type; the queue still generates its own message
// ID. Queue limits on message size may be below [Options.MaxBodySize]. A
// payload type that must survive across releases while messages are queued
// should be an application-owned DTO rather than a vendor SDK type; [Event.Map]
// reuses the provider decoder for that conversion. A nil dispatcher, an invalid
// job or an invalid event is invalid. The dispatcher remains shared; its owner
// manages any required lifecycle independently of this receiver. Like [Handle],
// it returns a [Binding] for [Options.Bindings].
//
// Example:
//
//	invoicePaid := acmewebhook.InvoicePaid.Map(func(invoice acmewebhook.Invoice) (InvoiceDTO, error) {
//		return InvoiceDTO{ID: invoice.ID}, nil
//	})
//	job := queue.NewJob[webhook.Delivery[InvoiceDTO]]("invoice-paid")
//	binding := webhook.Dispatch(invoicePaid, dispatcher, job)
func Dispatch[E, P any](
	definition Event[E, P],
	dispatcher *queue.Dispatcher,
	job queue.Job[Delivery[P]],
) Binding {
	if dispatcher == nil {
		return Binding{err: fmt.Errorf("%w: Dispatch %q: dispatcher must not be nil", ErrInvalid, definition.key)}
	}

	if err := job.Err(); err != nil {
		return Binding{err: fmt.Errorf("%w: Dispatch %q: %w", ErrInvalid, definition.key, err)}
	}

	return Handle(definition, func(ctx context.Context, delivery Delivery[P]) error {
		return dispatcher.Dispatch(ctx, job, delivery)
	})
}

// bindEvents checks every binding against the source's envelope type E and
// indexes them by event key. It reports the first problem wrapping
// [ErrInvalid]: a binding that failed to build, a zero Binding, an event
// decoding another envelope type, or a key bound twice.
func bindEvents[E any](bindings []Binding) (map[string]binding[E], error) {
	bound := make(map[string]binding[E], len(bindings))

	for _, item := range bindings {
		if item.err != nil {
			return nil, item.err
		}

		if item.bind == nil {
			return nil, fmt.Errorf("%w: a binding was not built with Handle or Dispatch", ErrInvalid)
		}

		typed, ok := item.bind.(binding[E])

		if !ok {
			return nil, fmt.Errorf("%w: event %q decodes a different envelope type than the source", ErrInvalid, item.key)
		}

		if _, duplicate := bound[item.key]; duplicate {
			return nil, fmt.Errorf("%w: event %q is already bound", ErrInvalid, item.key)
		}

		bound[item.key] = typed
	}

	return bound, nil
}
