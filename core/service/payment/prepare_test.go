package payment_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/payment"
)

// TestPrepareOptionsPublishDetachedValues checks the Money ownership boundaries
// and that every optional preparation setting is captured.
func TestPrepareOptionsPublishDetachedValues(t *testing.T) {
	t.Parallel()

	amount := payment.Money{Amount: 1200, Currency: "USD"}
	request := payment.NewPreparePaymentRequest(amount, "prepare-1", {
		Description:     "Book",
		Reference:       "order-1",
		Channel:         payment.ClientChannelIOS,
		ReturnURL:       "com.example.shop:/payment",
		DeviceReference: "device-1",
	})

	amount.Amount = 1
	copy := request.Amount()
	copy.Amount = 2

	if copy.Amount == request.Amount().Amount {
		t.Fatal("Money getter did not detach")
	}

	if request.Amount().Amount != 1200 || request.Description() != "Book" {
		t.Fatal("owned values changed")
	}

	if request.Reference() != "order-1" || request.Channel() != payment.ClientChannelIOS {
		t.Fatal("options changed publication")
	}

	if request.ReturnURL() != "com.example.shop:/payment" || request.DeviceReference() != "device-1" {
		t.Fatal("callback or device reference changed")
	}

	if request.IdempotencyKey() != "prepare-1" || request.Err() != nil {
		t.Fatal("published required values changed")
	}
}

// TestPrepareOptionsApplyOnInvalidInput checks that later literals win and that
// required-input errors keep precedence, including after valid optional input.
func TestPrepareOptionsApplyOnInvalidInput(t *testing.T) {
	t.Parallel()

	request := payment.NewPreparePaymentRequest(payment.Money{}, "", {
		Description: "first",
	}, {
		Description: "second",
	})

	if request.Description() != "second" {
		t.Fatal("later literal did not replace the description")
	}

	if !strings.Contains(request.Err().Error(), "positive") {
		t.Fatal("required error lost precedence")
	}
}

// TestPrepareFirstInvalidSettingIsReported checks that several invalid optional
// settings report the first one in declaration order.
func TestPrepareFirstInvalidSettingIsReported(t *testing.T) {
	t.Parallel()

	request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1", {
		Reference: "bad\n",
		Channel:   "unknown",
		ReturnURL: "javascript:alert(1)",
	})

	if !errors.Is(request.Err(), payment.ErrInvalidRequest) {
		t.Fatal("invalid settings accepted")
	}

	if !strings.Contains(request.Err().Error(), "reference") {
		t.Fatal("first invalid setting replaced")
	}
}

// TestPrepareAcceptsOptionalCallbackURIs keeps safe hosted destinations and native
// SDK callback syntax separate from application scheme/host authorization.
func TestPrepareAcceptsOptionalCallbackURIs(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"", "https://shop.example/paid", "http://localhost:8080/paid",
		"http://127.0.0.1/paid", "http://[::1]/paid", "com.example.shop:/payment", "myapp://payment/return", "myapp:payment"} {
		request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1",
			{
				ReturnURL: location,
			})

		if err := request.Err(); err != nil {
			t.Fatalf("callback %q: %v", location, err)
		}

		if request.ReturnURL() != location {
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
		request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1",
			{
				ReturnURL: location,
			})

		if !errors.Is(request.Err(), payment.ErrInvalidRequest) {
			t.Fatalf("unsafe callback accepted: %q", location)
		}
	}
}

// TestPrepareRejectsUnsafeDeviceReferences applies the opaque 255-byte policy,
// not a rune count or generic provider-specific metadata escape hatch.
func TestPrepareRejectsUnsafeDeviceReferences(t *testing.T) {
	t.Parallel()

	for _, reference := range []string{"two words", "device\n", "device\x00", "device\u2003", "\xff", strings.Repeat("a", 256)} {
		request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1",
			{
				DeviceReference: reference,
			})

		if !errors.Is(request.Err(), payment.ErrInvalidRequest) {
			t.Fatal("unsafe device reference accepted")
		}
	}
}

// TestPrepareDeviceReferenceAndChannelLimits accepts omission and exact byte
// limits while constraining client platform values to the portable vocabulary.
func TestPrepareDeviceReferenceAndChannelLimits(t *testing.T) {
	t.Parallel()

	for _, channel := range []payment.ClientChannel{"", payment.ClientChannelWeb, payment.ClientChannelIOS, payment.ClientChannelAndroid} {
		request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1",
			{
				Channel:         channel,
				DeviceReference: strings.Repeat("a", 255),
			})

		if err := request.Err(); err != nil {
			t.Fatal(err)
		}
	}

	request := payment.NewPreparePaymentRequest(payment.Money{Amount: 100, Currency: "USD"}, "prepare-1",
		{
			Channel: "windows",
		})

	if !errors.Is(request.Err(), payment.ErrInvalidRequest) {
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

	request := payment.NewPreparePaymentRequest(payment.Money{Amount: 1200, Currency: "USD"}, "prepare-1",
		{
			Description:     "Book",
			Reference:       "order-1",
			Channel:         payment.ClientChannelIOS,
			ReturnURL:       "com.example.shop:/payment",
			DeviceReference: "device-1",
		})

	checkRequestCodec(t, request, `{"amount":{"amount":1200,"currency":"USD"},"idempotency_key":"prepare-1","description":"Book","reference":"order-1","channel":"ios","return_url":"com.example.shop:/payment","device_reference":"device-1"}`)
}
