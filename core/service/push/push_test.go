package push_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/push"
	"arkoren.dev/core/service/push/pushtest"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

func Example() {
	fake := pushtest.New()
	sender := push.New(fake, {
		TTL: time.Hour,
	})

	receipt, err := sender.Send(context.Background(), {
		To:    push.Token("device-registration"),
		Title: "Order ready",
		Body:  "Collect your order.",
		Data:  {"order": "42"},
		TTL:   -1,
	})

	if err != nil {
		fmt.Println("submission failed")

		return
	}

	fmt.Println(receipt.ID)
	fmt.Println(fake.Sent()[0].Config.TTL)
	// Output:
	// fake-1
	// 0s
}

func ExampleCheckSend() {
	message := push.Message{
		To:    push.Token("native"),
		Title: "Ready",
	}

	err := push.CheckSend(context.Background(), message, push.SendConfig{})
	fmt.Println(err)
	// Output: <nil>
}

// TestSenderTelemetryKeepsUnknownAcceptanceAheadOfCancellation observes the
// public span, metrics, event, and returned causes for one uncertain submission.
func TestSenderTelemetryKeepsUnknownAcceptanceAheadOfCancellation(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	bus := event.New()
	var observed push.SubmissionEvent

	stop, err := bus.Listen(push.Failed, func(_ context.Context, payload push.SubmissionEvent) error {
		observed = payload

		return nil
	})

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(stop)

	cause := errors.New("private-provider-diagnostic")
	fake := pushtest.New()
	fake.FailNext(errors.Join(context.Canceled, push.ErrUnavailable, cause, push.ErrOutcomeUnknown))

	sender := push.New(fake, {
		Telemetry: traces.Telemetry(t),
		Events:    bus,
	})

	receipt, err := sender.Send(t.Context(), {
		To:    push.Token("private-token"),
		Title: "private-title",
	})

	for _, target := range []error{context.Canceled, push.ErrUnavailable, cause, push.ErrOutcomeUnknown} {
		if !errors.Is(err, target) {
			t.Fatalf("Send lost cause %v", target)
		}
	}

	if receipt != (push.Receipt{}) || observed.ErrorClass != "outcome_unknown" {
		t.Fatalf("receipt = %v, event = %+v", receipt, observed)
	}

	traces.AssertSpan(t, "push send", telemetry.String("error.type", "push.ErrOutcomeUnknown"))
	traces.AssertCounter(t, "arkoren.push.operations", 1, telemetry.String("error.type", "push.ErrOutcomeUnknown"))
	traces.AssertHistogram(t, "arkoren.push.operation.duration", 1, telemetry.String("error.type", "push.ErrOutcomeUnknown"))

	if strings.Contains(fmt.Sprint(traces.Spans(), traces.Metrics(), observed), "private-") {
		t.Fatal("submission diagnostics disclosed private data")
	}
}

// TestSenderTelemetryKeepsUnknownAcceptanceAheadOfDeadline preserves uncertainty
// when a dispatched submission outlives its deadline, without losing either cause.
func TestSenderTelemetryKeepsUnknownAcceptanceAheadOfDeadline(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	fake := pushtest.New()
	fake.FailNext(errors.Join(context.DeadlineExceeded, push.ErrOutcomeUnknown))

	sender := push.New(fake, {
		Telemetry: traces.Telemetry(t),
	})

	_, err := sender.Send(t.Context(), {
		To:    push.Token("native-token"),
		Title: "Ready",
	})

	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, push.ErrOutcomeUnknown) {
		t.Fatalf("Send lost deadline or uncertainty: %v", err)
	}

	traces.AssertSpan(t, "push send", telemetry.String("error.type", "push.ErrOutcomeUnknown"))
	traces.AssertCounter(t, "arkoren.push.operations", 1, telemetry.String("error.type", "push.ErrOutcomeUnknown"))
	traces.AssertHistogram(t, "arkoren.push.operation.duration", 1, telemetry.String("error.type", "push.ErrOutcomeUnknown"))
}

func TestSenderTelemetryRecordsOnlyBoundedOperation(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	instrumentation := traces.Telemetry(t)
	fake := pushtest.New()
	sender := push.New(fake, {
		Telemetry: instrumentation,
	})

	_, err := sender.Send(t.Context(), {
		To:    browserSubscription(t),
		Title: "private-title",
		Body:  "private-body",
		Data:  map[string]string{"private-key": "private-data"},
	})

	if err != nil {
		t.Fatal(err)
	}

	traces.AssertSpan(t, "push send", telemetry.String("arkoren.push.operation", "send"))
	traces.AssertSpanCount(t, 1)
	traces.AssertCounter(t, "arkoren.push.operations", 1, telemetry.String("arkoren.push.operation", "send"))
	traces.AssertHistogram(t, "arkoren.push.operation.duration", 1, telemetry.String("arkoren.push.operation", "send"))

	span := traces.Spans()[0]

	if span.Kind != telemetry.Client || len(span.Attrs) != 1 || len(span.Events) != 0 {
		t.Fatal("unexpected telemetry shape")
	}

	recorded := fmt.Sprintf("%+v %+v", traces.Spans(), traces.Metrics())
	registration := browserSubscription(t)

	for _, secret := range []string{
		registration.Endpoint, registration.Keys.Auth, registration.Keys.P256DH,
		"private-title", "private-body", "private-key", "private-data", "fake-1",
	} {
		if strings.Contains(recorded, secret) {
			t.Fatal("sensitive content entered telemetry")
		}
	}
}

func TestSenderTelemetryClassifiesWithoutErrorTextOrToken(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	instrumentation := traces.Telemetry(t)
	fake := pushtest.New()
	cause := errors.New("private-provider-error-text")
	fake.FailNext(errors.Join(push.ErrUnavailable, cause))

	sender := push.New(fake, {
		Telemetry: instrumentation,
	})

	_, err := sender.Send(t.Context(), {
		To:    push.Token("private-native-token"),
		Title: "private-title",
	})

	if !errors.Is(err, cause) {
		t.Fatal("driver cause not preserved")
	}

	traces.AssertSpan(t, "push send", telemetry.String("error.type", "push.ErrUnavailable"))
	traces.AssertCounter(t, "arkoren.push.operations", 1,
		telemetry.String("arkoren.push.operation", "send"), telemetry.String("error.type", "push.ErrUnavailable"))

	recorded := fmt.Sprintf("%+v %+v", traces.Spans(), traces.Metrics())

	for _, secret := range []string{"private-provider-error-text", "private-native-token", "private-title"} {
		if strings.Contains(recorded, secret) {
			t.Fatal("error or token entered telemetry")
		}
	}
}

func TestSenderInvalidInputDoesNotEmitTelemetry(t *testing.T) {
	t.Parallel()

	traces := telemetrytest.New()
	instrumentation := traces.Telemetry(t)
	sender := push.New(pushtest.New(), {
		Telemetry: instrumentation,
	})

	if _, err := sender.Send(t.Context(), push.Message{}); !errors.Is(err, push.ErrInvalidMessage) {
		t.Fatalf("invalid input error = %v", err)
	}

	traces.AssertSpanCount(t, 0)

	if len(traces.Metrics()) != 0 {
		t.Fatal("invalid input allocated telemetry instruments")
	}
}

func TestSenderResolvesTelemetryDefaultOnEveryCall(t *testing.T) {
	previous := telemetry.Default()
	t.Cleanup(func() {
		telemetry.SetDefault(previous)
	})

	telemetry.SetDefault(nil)

	sender := push.New(pushtest.New())
	message := push.Message{
		To:    push.Token("native"),
		Title: "Ready",
	}

	if _, err := sender.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	first := telemetrytest.New()
	telemetry.SetDefault(first.Telemetry(t))

	if _, err := sender.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	second := telemetrytest.New()
	telemetry.SetDefault(second.Telemetry(t))

	if _, err := sender.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	telemetry.SetDefault(nil)

	if _, err := sender.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	first.AssertSpanCount(t, 1)
	second.AssertSpanCount(t, 1)
}

func TestSenderExplicitOffOverridesEnabledDefault(t *testing.T) {
	previous := telemetry.Default()
	t.Cleanup(func() {
		telemetry.SetDefault(previous)
	})

	traces := telemetrytest.New()
	telemetry.SetDefault(traces.Telemetry(t))

	sender := push.New(pushtest.New(), {
		Telemetry: telemetry.New(nil),
	})

	if _, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	}); err != nil {
		t.Fatal(err)
	}

	traces.AssertSpanCount(t, 0)
}

func TestSenderUsesDefaultTTL(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()

	if _, err := push.New(fake).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	}); err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != 24*time.Hour {
		t.Fatal("default TTL not applied")
	}
}

func TestSenderZeroTTLInheritsConfiguredDefault(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	sender := push.New(fake, {
		TTL: 2 * time.Hour,
	})

	if _, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   0,
	}); err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != 2*time.Hour {
		t.Fatal("per-call zero failed to inherit configured TTL")
	}
}

func TestSenderLaterZeroTTLKeepsEarlierRetention(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	sender := push.New(fake, {
		TTL: time.Hour,
	}, {
		TTL: 0,
	})

	if _, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	}); err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != time.Hour {
		t.Fatal("zero in a later literal replaced an earlier retention")
	}
}

func TestSenderNegativeConstructionTTLDisablesRetention(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	sender := push.New(fake, {
		TTL: -time.Hour,
	})

	if _, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   0,
	}); err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != 0 {
		t.Fatal("negative default did not resolve to no-store")
	}
}

func TestSenderPositiveOptionOverridesNoStoreDefault(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	sender := push.New(fake, {
		TTL: -1,
	})

	_, err := sender.Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   time.Hour,
	})

	if err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != time.Hour {
		t.Fatal("positive override ignored")
	}
}

func TestSenderNegativeTTLResolvesNoStore(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()

	_, err := push.New(fake).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   -1,
	})

	if err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != 0 {
		t.Fatal("negative TTL did not resolve to no-store")
	}
}

func TestSenderMessageTTLHasNoGlobalRestrictions(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	ttl := 40*24*time.Hour + time.Nanosecond

	_, err := push.New(fake).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   ttl,
	})

	if err != nil {
		t.Fatal(err)
	}

	if fake.Sent()[0].Config.TTL != ttl {
		t.Fatal("portable policy was clamped or rounded")
	}
}

func TestSenderRejectsNilDriver(t *testing.T) {
	t.Parallel()

	receipt, err := push.New(nil).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	})

	if !errors.Is(err, push.ErrInvalidMessage) || receipt != (push.Receipt{}) {
		t.Fatalf("nil driver result = %v, %v", receipt, err)
	}
}

func TestSenderRejectsInvalidMessageBeforeDriver(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()

	receipt, err := push.New(fake).Send(t.Context(), push.Message{})

	if !errors.Is(err, push.ErrInvalidMessage) || receipt != (push.Receipt{}) {
		t.Fatalf("invalid message result = %v, %v", receipt, err)
	}

	fake.AssertNothingSent(t)
}

func TestSenderRejectsNilContext(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	var ctx context.Context

	receipt, err := push.New(fake).Send(ctx, {
		To:    push.Token("native"),
		Title: "Ready",
	})

	if !errors.Is(err, push.ErrInvalidMessage) || receipt != (push.Receipt{}) {
		t.Fatalf("nil context result = %v, %v", receipt, err)
	}

	fake.AssertNothingSent(t)
}

func TestCheckSendPrioritizesContextOverInvalidDeclaration(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := push.CheckSend(ctx, push.Message{}, push.SendConfig{TTL: -1})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("preflight error = %v", err)
	}
}

func TestSenderPreservesErrorIdentityAndDoesNotRetry(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	cause := errors.New("native failure")
	failure := errors.Join(push.ErrOutcomeUnknown, cause, context.Canceled)
	fake.FailNext(failure)

	receipt, err := push.New(fake).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	})

	if !errors.Is(err, cause) || !errors.Is(err, push.ErrOutcomeUnknown) || !errors.Is(err, context.Canceled) {
		t.Fatalf("error identities lost: %v", err)
	}

	if receipt != (push.Receipt{}) {
		t.Fatal("failure returned nonzero receipt")
	}

	fake.AssertNothingSent(t)
}

// fixedDriver scripts a raw response to verify facade boundary behavior for
// optional IDs and incorrectly nonzero receipts accompanying backend errors.
type fixedDriver struct {
	// receipt is the raw return value, including deliberately invalid replies.
	receipt push.Receipt

	// err is returned unchanged for error-identity checks.
	err error
}

// Send returns scripted values without I/O or mutation; input validation is
// exercised separately against real preflight and the outbound fake.
func (driver fixedDriver) Send(context.Context, push.Message, push.SendConfig) (push.Receipt, error) {
	return driver.receipt, driver.err
}

func TestSenderDiscardsReceiptOnDriverError(t *testing.T) {
	t.Parallel()

	driver := fixedDriver{receipt: push.Receipt{ID: "must-not-escape"}, err: push.ErrUnavailable}

	receipt, err := push.New(driver).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	})

	if !errors.Is(err, push.ErrUnavailable) || receipt != (push.Receipt{}) {
		t.Fatalf("failed result = %v, %v", receipt, err)
	}
}

func TestSenderAllowsSuccessfulReceiptWithoutID(t *testing.T) {
	t.Parallel()

	receipt, err := push.New(fixedDriver{}).Send(t.Context(), {
		To:    push.Token("native"),
		Title: "Ready",
	})

	if err != nil || receipt != (push.Receipt{}) {
		t.Fatalf("empty acceptance result = %v, %v", receipt, err)
	}
}

// wrappedDriver forwards the complete contract and exposes the underlying
// backend using the repository's standard typed Unwrap convention.
type wrappedDriver struct {
	push.Driver
}

// Unwrap reveals the wrapped backend without hiding the Driver contract.
func (driver wrappedDriver) Unwrap() push.Driver {
	return driver.Driver
}

func TestSenderDriverLookupTraversesWrappers(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	wrapper := wrappedDriver{Driver: fake}
	sender := push.New(wrapper)

	if sender.Driver() != wrapper {
		t.Fatal("Driver did not preserve original wrapper")
	}

	backend, ok := sender.DriverAs[*pushtest.Fake]()

	if !ok || backend != fake {
		t.Fatal("DriverAs failed to unwrap")
	}

	missing, ok := sender.DriverAs[*push.Sender]()

	if ok || missing != nil {
		t.Fatal("DriverAs returned nonexistent type")
	}
}

func TestSenderConcurrentSend(t *testing.T) {
	t.Parallel()

	fake := pushtest.New()
	sender := push.New(fake)
	message := push.Message{
		To:    push.Token("native"),
		Title: "Ready",
		TTL:   time.Hour,
	}
	var workers sync.WaitGroup

	for range 8 {
		workers.Go(func() {
			if _, err := sender.Send(t.Context(), message); err != nil {
				t.Error(err)
			}
		})
	}

	workers.Wait()

	fake.AssertSentCount(t, 8)
}

// TestSenderGivesDriverResolvedRetentionOnly verifies the driver sees the
// resolved retention in its config and a message whose TTL is cleared, so the
// facade's inherit/override/no-store request can never be mistaken for it.
func TestSenderGivesDriverResolvedRetentionOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ttl  time.Duration
		want time.Duration
	}{
		{name: "zero inherits the sender default", ttl: 0, want: 2 * time.Hour},
		{name: "positive overrides", ttl: time.Minute, want: time.Minute},
		{name: "negative requests no-store", ttl: -1, want: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			fake := pushtest.New()
			sender := push.New(fake, {
				TTL: 2 * time.Hour,
			})

			_, err := sender.Send(t.Context(), {
				To:    push.Token("native"),
				Title: "Ready",
				TTL:   test.ttl,
			})

			if err != nil {
				t.Fatal(err)
			}

			sent := fake.Sent()[0]

			if sent.Config.TTL != test.want || sent.Message.TTL != 0 {
				t.Fatalf("driver saw config TTL %v and message TTL %v, want %v and 0", sent.Config.TTL, sent.Message.TTL, test.want)
			}
		})
	}
}
