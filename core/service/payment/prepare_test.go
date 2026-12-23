package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/payment"
)

// TestPrepareAcceptsEveryField checks that a request using every optional field
// is valid and that Money is a value, so editing a copy cannot change it.
func TestPrepareAcceptsEveryField(t *testing.T) {
	t.Parallel()

	request := payment.PreparePaymentRequest{
		Amount:          {Amount: 1200, Currency: "USD"},
		IdempotencyKey:  "prepare-1",
		Description:     "Book",
		Reference:       "order-1",
		Channel:         payment.ClientChannelIOS,
		ReturnURL:       "com.example.shop:/payment",
		DeviceReference: "device-1",
	}
	amount := request.Amount
	amount.Amount = 1

	if request.Amount.Amount != 1200 {
		t.Fatal("Money was shared")
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestPrepareRequiredErrorsPrecedeOptional checks that an invalid amount is
// reported ahead of invalid optional text.
func TestPrepareRequiredErrorsPrecedeOptional(t *testing.T) {
	t.Parallel()

	request := payment.PreparePaymentRequest{
		Description: "bad\n",
	}

	if !strings.Contains(request.Validate(t.Context()).Error(), "positive") {
		t.Fatal("required error lost precedence")
	}
}

// TestPrepareFirstInvalidSettingIsReported checks that several invalid optional
// settings report the first one in declaration order.
func TestPrepareFirstInvalidSettingIsReported(t *testing.T) {
	t.Parallel()

	request := payment.PreparePaymentRequest{
		Amount:         payment.Money{Amount: 100, Currency: "USD"},
		IdempotencyKey: "prepare-1",
		Reference:      "bad\n",
		Channel:        "unknown",
		ReturnURL:      "javascript:alert(1)",
	}

	if !errors.Is(request.Validate(t.Context()), payment.ErrInvalidRequest) {
		t.Fatal("invalid settings accepted")
	}

	if !strings.Contains(request.Validate(t.Context()).Error(), "reference") {
		t.Fatal("first invalid setting replaced")
	}
}

// TestPrepareAcceptsOptionalCallbackURIs keeps safe hosted destinations and native
// SDK callback syntax separate from application scheme/host authorization.
func TestPrepareAcceptsOptionalCallbackURIs(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"", "https://shop.example/paid", "http://localhost:8080/paid",
		"http://127.0.0.1/paid", "http://[::1]/paid", "com.example.shop:/payment", "myapp://payment/return", "myapp:payment"} {
		request := payment.PreparePaymentRequest{
			Amount:         payment.Money{Amount: 100, Currency: "USD"},
			IdempotencyKey: "prepare-1",
			ReturnURL:      location,
		}

		if err := request.Validate(t.Context()); err != nil {
			t.Fatalf("callback %q: %v", location, err)
		}

		if request.ReturnURL != location {
			t.Fatal("callback normalized")
		}
	}
}

// TestPrepareRejectsUnsafeCallbackURIs rejects executable/content schemes,
// credentials, controls, remote cleartext HTTP, and malformed destinations.
func TestPrepareRejectsUnsafeCallbackURIs(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"/relative", "//host/path", "http://shop.example/paid", "http://127.0.0.1.example/paid",
		"javascript:alert(1)", "JAVASCRIPT:alert(1)", "data:text/plain,test", "file:///private/file", "content://device/1",
		"myapp://user:password@host/paid", "myapp://host/%0a", "myapp://host/%C2%85", "myapp://host/\n",
		"myapp://host/paid#", "myapp://host/paid#fragment",
		"myapp:", "myapp://host/with space", "myapp://host/%zz", "https://user:password@shop.example/paid"} {
		request := payment.PreparePaymentRequest{
			Amount:         payment.Money{Amount: 100, Currency: "USD"},
			IdempotencyKey: "prepare-1",
			ReturnURL:      location,
		}

		if !errors.Is(request.Validate(t.Context()), payment.ErrInvalidRequest) {
			t.Fatalf("unsafe callback accepted: %q", location)
		}
	}
}

// TestPrepareRejectsUnsafeDeviceReferences applies the opaque 255-byte policy,
// not a rune count or generic provider-specific metadata escape hatch.
func TestPrepareRejectsUnsafeDeviceReferences(t *testing.T) {
	t.Parallel()

	for _, reference := range []string{"two words", "device\n", "device\x00", "device\u2003", "\xff", strings.Repeat("a", 256)} {
		request := payment.PreparePaymentRequest{
			Amount:          payment.Money{Amount: 100, Currency: "USD"},
			IdempotencyKey:  "prepare-1",
			DeviceReference: reference,
		}

		if !errors.Is(request.Validate(t.Context()), payment.ErrInvalidRequest) {
			t.Fatal("unsafe device reference accepted")
		}
	}
}

// TestPrepareDeviceReferenceAndChannelLimits accepts omission and exact byte
// limits while constraining client platform values to the portable vocabulary.
func TestPrepareDeviceReferenceAndChannelLimits(t *testing.T) {
	t.Parallel()

	for _, channel := range []payment.ClientChannel{"", payment.ClientChannelWeb, payment.ClientChannelIOS, payment.ClientChannelAndroid} {
		request := payment.PreparePaymentRequest{
			Amount:          payment.Money{Amount: 100, Currency: "USD"},
			IdempotencyKey:  "prepare-1",
			Channel:         channel,
			DeviceReference: strings.Repeat("a", 255),
		}

		if err := request.Validate(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	request := payment.PreparePaymentRequest{
		Amount:         payment.Money{Amount: 100, Currency: "USD"},
		IdempotencyKey: "prepare-1",
		Channel:        "windows",
	}

	if !errors.Is(request.Validate(t.Context()), payment.ErrInvalidRequest) {
		t.Fatal("unknown platform accepted")
	}
}

// TestPreparationContextPrecedesInvalidRequest checks nil, canceled, and expired
// contexts before sticky domain errors, without any driver dispatch.
func TestPreparationContextPrecedesInvalidRequest(t *testing.T) {
	t.Parallel()

	request := payment.PreparePaymentRequest{}
	var emptyContext context.Context

	if !errors.Is(request.Validate(emptyContext), payment.ErrInvalidRequest) {
		t.Fatal("nil context accepted")
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if !errors.Is(request.Validate(ctx), context.Canceled) {
		t.Fatal("domain error displaced cancellation")
	}

	if !errors.Is(payment.SessionID("").Validate(ctx), context.Canceled) {
		t.Fatal("session error displaced cancellation")
	}

	expired, release := context.WithDeadline(t.Context(), time.Time{})
	t.Cleanup(release)

	if !errors.Is(request.Validate(expired), context.DeadlineExceeded) {
		t.Fatal("expired context displaced")
	}
}

// TestPreparePaymentRequestCodec checks every portable handoff field. Optional
// native callbacks belong here, not in the stricter hosted checkout payload.
func TestPreparePaymentRequestCodec(t *testing.T) {
	t.Parallel()

	request := payment.PreparePaymentRequest{
		Amount:          payment.Money{Amount: 1200, Currency: "USD"},
		IdempotencyKey:  "prepare-1",
		Description:     "Book",
		Reference:       "order-1",
		Channel:         payment.ClientChannelIOS,
		ReturnURL:       "com.example.shop:/payment",
		DeviceReference: "device-1",
	}

	checkRequestCodec(t, request, `{"amount":{"amount":1200,"currency":"USD"},"idempotency_key":"prepare-1","description":"Book","reference":"order-1","channel":"ios","return_url":"com.example.shop:/payment","device_reference":"device-1"}`)
}
