package webhook

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
	"arkoren.dev/core/service/queue"
	"arkoren.dev/core/service/queue/queuetest"
)

// noopSource authenticates every request as an "event" delivery.
func noopSource() Source[string] {
	return NewSource(func(*http.Request, []byte) (Delivery[string], error) {
		return Delivery[string]{Type: "event", Payload: "payload"}, nil
	})
}

// noopEvent decodes the envelope unchanged.
var noopEvent = NewEvent("event", func(envelope string) (string, error) {
	return envelope, nil
})

// bindNoop binds noopEvent to a handler that does nothing.
var bindNoop = Options{
	Bindings: {
		Handle(noopEvent, func(context.Context, Delivery[string]) error { return nil }),
	},
}

// invalid builds a handler and returns its construction error.
func invalid(source Source[string], layers ...Options) error {
	_, err := Handler(source, layers...)

	return err
}

// TestHandlerCopiesLiteralContents checks editing the literal's lists after
// construction cannot change the published body limit, bindings or rejections.
func TestHandlerCopiesLiteralContents(t *testing.T) {
	t.Parallel()

	source := NewSource(func(*http.Request, []byte) (Delivery[string], error) {
		return Delivery[string]{Type: "later", Payload: "payload"}, nil
	})
	accepted := false
	later := NewEvent("later", func(envelope string) (string, error) {
		return envelope, nil
	})
	layer := Options{
		Bindings: {
			Handle(noopEvent, func(context.Context, Delivery[string]) error { return nil }),
		},
		Reject: {
			{
				Status: http.StatusUnauthorized,
				Errors: {
					errors.New("one"),
				},
			},
		},
	}
	handler, err := Handler(source, layer)

	if err != nil {
		t.Fatal(err)
	}

	layer.Bindings[0] = Handle(later, func(context.Context, Delivery[string]) error {
		accepted = true

		return nil
	})
	layer.Reject[0].Errors[0] = nil

	response := handler.Record(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("x")))

	if response.StatusCode != http.StatusOK || accepted {
		t.Fatalf("status = %d accepted = %v, want acknowledged unbound event", response.StatusCode, accepted)
	}
}

// TestHandlerLaterLayerReplacesLists checks a later Bindings list replaces the
// earlier one whole, and slices.Concat joins lists from several owners.
func TestHandlerLaterLayerReplacesLists(t *testing.T) {
	t.Parallel()

	other := NewEvent("other", func(envelope string) (string, error) {
		return envelope, nil
	})
	bindOther := Binding(Handle(other, func(context.Context, Delivery[string]) error { return nil }))

	if err := invalid(noopSource(), bindNoop, Options{
		Bindings: {
			bindOther,
		},
	}); err != nil {
		t.Fatalf("replacing list: %v", err)
	}

	joined := Options{
		Bindings: slices.Concat(bindNoop.Bindings, []Binding{bindOther}),
	}

	if err := invalid(noopSource(), joined); err != nil {
		t.Fatalf("joined list: %v", err)
	}

	if err := invalid(noopSource(), joined, bindNoop); err != nil {
		t.Fatalf("later single binding: %v", err)
	}

	if err := invalid(noopSource(), Options{
		Bindings: slices.Concat(joined.Bindings, bindNoop.Bindings),
	}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("duplicate in joined list = %v, want ErrInvalid", err)
	}
}

// TestHandlerRejectsInvalidSource checks a zero Source and nil verify.
func TestHandlerRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	if err := invalid(Source[string]{}, bindNoop); !errors.Is(err, ErrInvalid) {
		t.Fatalf("zero source error = %v, want ErrInvalid", err)
	}

	if err := NewSource[string](nil).Err(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nil verify error = %v, want ErrInvalid", err)
	}
}

// TestHandlerRejectsNoBindings checks a receiver that handles nothing, with no
// literal, an empty literal and an empty list.
func TestHandlerRejectsNoBindings(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]Options{nil, {
		{},
	}, {
		{
			Bindings: []Binding{},
		},
	}} {
		if err := invalid(noopSource(), layers...); !errors.Is(err, ErrInvalid) {
			t.Fatalf("error = %v, want ErrInvalid", err)
		}
	}
}

// TestHandlerRejectsDuplicateBinding checks one owner per event key.
func TestHandlerRejectsDuplicateBinding(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), Options{
		Bindings: slices.Concat(bindNoop.Bindings, bindNoop.Bindings),
	})

	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
}

// TestHandlerRejectsZeroBinding checks a Binding not built by Handle or Dispatch.
func TestHandlerRejectsZeroBinding(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), Options{
		Bindings: {
			{},
		},
	})

	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
}

// TestHandlerRejectsEnvelopeMismatch checks a binding whose event decodes
// another envelope type than the source fails at construction.
func TestHandlerRejectsEnvelopeMismatch(t *testing.T) {
	t.Parallel()

	foreign := NewEvent("event", func(envelope int) (string, error) {
		return "", nil
	})
	err := invalid(noopSource(), Options{
		Bindings: {
			Handle(foreign, func(context.Context, Delivery[string]) error { return nil }),
		},
	})

	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "different envelope type") {
		t.Fatalf("error = %v, want envelope mismatch", err)
	}
}

// TestHandlerRejectsInvalidEvents checks the zero Event and bad keys.
func TestHandlerRejectsInvalidEvents(t *testing.T) {
	t.Parallel()

	decode := func(envelope string) (string, error) { return envelope, nil }

	bad := []Event[string, string]{
		{},
		NewEvent("", decode),
		NewEvent("line\nbreak", decode),
		NewEvent[string, string]("event", nil),
	}

	for _, event := range bad {
		if event.Err() == nil || !errors.Is(event.Err(), ErrInvalid) {
			t.Fatalf("event %q error = %v, want ErrInvalid", event.Key(), event.Err())
		}

		err := invalid(noopSource(), Options{
			Bindings: {
				Handle(event, func(context.Context, Delivery[string]) error { return nil }),
			},
		})

		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("Handle(%q) error = %v, want ErrInvalid", event.Key(), err)
		}
	}
}

// TestEventKeysAreOpaque checks provider keys with punctuation and length are valid.
func TestEventKeysAreOpaque(t *testing.T) {
	t.Parallel()

	decode := func(envelope string) (string, error) { return envelope, nil }

	for _, key := range []string{"payment_intent.succeeded", "pull_request", "Org/Repo:Event", strings.Repeat("k", 300)} {
		if err := NewEvent(key, decode).Err(); err != nil {
			t.Fatalf("key %q error = %v", key, err)
		}
	}
}

// TestHandlerRejectsNilAccept checks a nil handler.
func TestHandlerRejectsNilAccept(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), Options{
		Bindings: {
			Handle(noopEvent, nil),
		},
	})

	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
}

// TestDeduplicateRejectsNilCache checks diagnostics identify the missing cache
// rather than listing unrelated requirements.
func TestDeduplicateRejectsNilCache(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), bindNoop, Options{
		Deduplicate: {
			Namespace: cache.NewNamespace[bool]("billing"),
		},
	})

	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "cache must not be nil") {
		t.Fatalf("error = %v, want invalid nil cache diagnostic", err)
	}
}

// TestDeduplicateRejectsZeroNamespace checks an omitted identity is invalid,
// rather than silently using a shared namespace.
func TestDeduplicateRejectsZeroNamespace(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), bindNoop, Options{
		Deduplicate: {
			Cache: cache.New(memorycache.New()),
		},
	})

	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "invalid namespace") {
		t.Fatalf("error = %v, want invalid namespace diagnostic", err)
	}
}

// TestDeduplicateRejectsNegativeTTL checks the duration's invalid sign is
// reported separately from the required cache and namespace.
func TestDeduplicateRejectsNegativeTTL(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), bindNoop, Options{
		Deduplicate: {
			Cache: cache.New(memorycache.New()),
			Namespace: cache.NewNamespace[bool]("billing", {
				TTL: -time.Second,
			}),
		},
	})

	if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "invalid ttl") {
		t.Fatalf("error = %v, want invalid negative ttl diagnostic", err)
	}
}

// TestHandlerValidatesMergedSettings checks validation runs on the merged value:
// a later literal repairs an invalid earlier field.
func TestHandlerValidatesMergedSettings(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), bindNoop, Options{
		MaxBodySize: -1,
		Deduplicate: {
			Namespace: cache.NewNamespace[bool]("billing"),
		},
	}, Options{
		MaxBodySize: 1024,
		Deduplicate: {
			Cache:     cache.New(memorycache.New()),
			Namespace: cache.NewNamespace[bool]("billing"),
		},
	})

	if err != nil {
		t.Fatalf("error = %v, want nil", err)
	}
}

// TestHandlerRejectsNegativeBodyLimit keeps body-limit validation covered
// independently of the deduplication settings and their diagnostics.
func TestHandlerRejectsNegativeBodyLimit(t *testing.T) {
	t.Parallel()

	err := invalid(noopSource(), bindNoop, Options{
		MaxBodySize: -1,
	})

	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
}

// TestHandlerRejectRefusesInvalidStatuses checks the allowed Reject statuses.
func TestHandlerRejectRefusesInvalidStatuses(t *testing.T) {
	t.Parallel()

	for _, status := range []int{200, 302, 500, http.StatusNotAcceptable, http.StatusGone, http.StatusRequestTimeout, http.StatusTooManyRequests} {
		err := invalid(noopSource(), bindNoop, Options{
			Reject: {
				{
					Status: status,
					Errors: {
						errors.New("x"),
					},
				},
			},
		})

		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("status %d error = %v, want ErrInvalid", status, err)
		}
	}
}

// TestHandlerRejectRefusesEmptyErrors checks Reject needs real errors.
func TestHandlerRejectRefusesEmptyErrors(t *testing.T) {
	t.Parallel()

	for _, errs := range [][]error{nil, {
		nil,
	}} {
		err := invalid(noopSource(), bindNoop, Options{
			Reject: {
				{
					Status: http.StatusUnauthorized,
					Errors: errs,
				},
			},
		})

		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("errors %v: error = %v, want ErrInvalid", errs, err)
		}
	}
}

// TestDispatchChecksLocallyVisibleConfiguration checks nil dispatcher, zero job.
func TestDispatchChecksLocallyVisibleConfiguration(t *testing.T) {
	t.Parallel()

	job := queue.NewJob[Delivery[string]]("event-job")
	dispatcher := queue.NewDispatcher(queuetest.New())
	nilDispatcher := invalid(noopSource(), Options{
		Bindings: {
			Dispatch(noopEvent, nil, job),
		},
	})

	zeroJob := invalid(noopSource(), Options{
		Bindings: {
			Dispatch(noopEvent, dispatcher, queue.Job[Delivery[string]]{}),
		},
	})

	if !errors.Is(nilDispatcher, ErrInvalid) || !errors.Is(zeroJob, ErrInvalid) {
		t.Fatalf("errors = %v, %v, want ErrInvalid", nilDispatcher, zeroJob)
	}
}
