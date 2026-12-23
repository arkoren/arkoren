package payment_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"arkoren.dev/core/service/payment"
)

// TestCheckoutUnsupportedCurrencyPreservesIdentity characterizes the existing
// request, dispatch-preflight, and encoding contract without changing money policy.
func TestCheckoutUnsupportedCurrencyPreservesIdentity(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 100, Currency: "XYZ"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: "order-unsupported",
	}

	_, err := json.Marshal(request)

	for _, failure := range []error{request.Validate(t.Context()), request.Validate(t.Context()), err} {
		if !errors.Is(failure, payment.ErrUnsupported) {
			t.Fatalf("currency failure = %v, want ErrUnsupported", failure)
		}

		if errors.Is(failure, payment.ErrInvalidRequest) {
			t.Fatal("unsupported currency was reclassified as invalid request")
		}
	}
}

func TestRequestValidationRejectsNilContext(t *testing.T) {
	t.Parallel()

	var ctx context.Context

	for _, request := range []interface{ Validate(context.Context) error }{
		payment.PreparePaymentRequest{}, payment.SessionID("session-1"),
		payment.CheckoutRequest{}, payment.SubscriptionCheckoutRequest{}, payment.CompleteCheckoutRequest{},
		payment.RefundRequest{}, payment.CancelSubscriptionRequest{}, payment.CheckoutID("cs_123"),
		payment.ID("pi_123"), payment.RefundID("re_123"), payment.SubscriptionID("sub_123"),
	} {
		if err := request.Validate(ctx); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("%T Validate(nil) = %v", request, err)
		}
	}
}

func TestRequestValidationPreservesCancellationBeforeInputErrors(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	for _, request := range []interface{ Validate(context.Context) error }{
		payment.PreparePaymentRequest{}, payment.SessionID(""),
		payment.CheckoutRequest{}, payment.SubscriptionCheckoutRequest{}, payment.CompleteCheckoutRequest{},
		payment.RefundRequest{}, payment.CancelSubscriptionRequest{}, payment.CheckoutID(""),
		payment.ID(""), payment.RefundID(""), payment.SubscriptionID(""),
	} {
		if err := request.Validate(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("%T Validate(canceled) = %v", request, err)
		}
	}
}

func TestRequestCancellationRetainsContextCause(t *testing.T) {
	t.Parallel()

	cause := errors.New("caller canceled checkout")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)

	err := (payment.CheckoutRequest{}).Validate(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Validate = %v, want context.Canceled", err)
	}

	if !errors.Is(context.Cause(ctx), cause) {
		t.Fatalf("context cause = %v", context.Cause(ctx))
	}
}

func TestCheckoutAcceptsLiteralSessionPlaceholder(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 1, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid?checkout={CHECKOUT_SESSION_ID}",
		IdempotencyKey: "8a72151e-c161-4a7e-873f-36a8fe2f706c",
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	if request.ReturnURL != "https://shop.example/paid?checkout={CHECKOUT_SESSION_ID}" {
		t.Fatalf("mutated return URL: %q", request.ReturnURL)
	}
}

func TestCheckoutAcceptsLocalDevelopmentRedirects(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"http://localhost:8080/paid", "http://127.0.0.1/paid", "http://[::1]/paid"} {
		request := payment.CheckoutRequest{
			Amount:         payment.Money{Amount: 1, Currency: "USD"},
			ReturnURL:      location,
			IdempotencyKey: "order-123",
			CancelURL:      location,
		}

		if err := request.Validate(t.Context()); err != nil {
			t.Fatalf("Validate(%q) = %v", location, err)
		}
	}
}

func TestCheckoutRejectsUnsafeRedirects(t *testing.T) {
	t.Parallel()

	for _, location := range []string{"", "/paid", "//shop.example/paid", "http://shop.example/paid",
		"https://user:password@shop.example/paid", "https://shop.example/paid#fragment",
		"https://shop.example/paid#", "https://shop.example/\npaid", "https://shop.example/%0Apaid",
		"https://shop.example/paid?value=%00", "http://127.0.0.1.example/paid", "javascript:alert(1)"} {
		request := payment.CheckoutRequest{
			Amount:         payment.Money{Amount: 1, Currency: "USD"},
			ReturnURL:      location,
			IdempotencyKey: "order-123",
		}

		if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("Validate(%q) = %v", location, err)
		}
	}
}

func TestCheckoutRejectsUnsafeCancelRedirect(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 1, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: "order-123",
		CancelURL:      "http://shop.example/cart",
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

func TestCheckoutRejectsEncodedRedirectControls(t *testing.T) {
	t.Parallel()

	for _, control := range []string{"%00", "%09", "%0a", "%0D%0a", "%7f", "%C2%85"} {
		request := payment.CheckoutRequest{
			Amount:         payment.Money{Amount: 1, Currency: "USD"},
			ReturnURL:      "https://shop.example/paid?value=" + control,
			IdempotencyKey: "order-123",
		}

		if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("Validate(%q) = %v", control, err)
		}
	}
}

func TestCheckoutRejectsNonpositiveAmounts(t *testing.T) {
	t.Parallel()

	for _, amount := range []int64{0, -1} {
		request := payment.CheckoutRequest{
			Amount:         payment.Money{Amount: amount, Currency: "USD"},
			ReturnURL:      "https://shop.example/paid",
			IdempotencyKey: "order-123",
		}

		if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("Validate(%d) = %v", amount, err)
		}
	}
}

func TestCheckoutRejectsInvalidIdempotencyKeys(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"", "a/b", "space key", "é", strings.Repeat("a", 39)} {
		request := payment.CheckoutRequest{
			Amount:         payment.Money{Amount: 1, Currency: "USD"},
			ReturnURL:      "https://shop.example/paid",
			IdempotencyKey: key,
		}

		if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("Validate(key %q) = %v", key, err)
		}
	}
}

func TestCheckoutTextLimitsCountRunes(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 1, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: strings.Repeat("a", 38),
		Description:    strings.Repeat("é", 127),
		Reference:      strings.Repeat("é", 127),
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	request = payment.CheckoutRequest{
		Amount:         request.Amount,
		ReturnURL:      request.ReturnURL,
		IdempotencyKey: request.IdempotencyKey,
		Description:    strings.Repeat("é", 128),
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

func TestCheckoutRejectsOverlongReference(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 1, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: "order-123",
		Reference:      strings.Repeat("é", 128),
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

func TestSubscriptionCheckoutValidatesPlanAndRedirects(t *testing.T) {
	t.Parallel()

	request := payment.SubscriptionCheckoutRequest{
		PlanReference:  "price_monthly",
		ReturnURL:      "https://shop.example/account",
		IdempotencyKey: "signup-123",
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	request = payment.SubscriptionCheckoutRequest{
		PlanReference:  "",
		ReturnURL:      request.ReturnURL,
		IdempotencyKey: request.IdempotencyKey,
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

// TestCheckoutRequestCodec preserves the previous hosted JSON shape while
// round-tripping through the immutable private payload.
func TestCheckoutRequestCodec(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 1200, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: "order-1",
		Description:    "Book",
		CancelURL:      "https://shop.example/cart",
		Reference:      "order-1",
	}

	checkRequestCodec(t, request, `{"amount":{"amount":1200,"currency":"USD"},"description":"Book","return_url":"https://shop.example/paid","cancel_url":"https://shop.example/cart","reference":"order-1","idempotency_key":"order-1"}`)
}

// TestSubscriptionCheckoutRequestCodec preserves existing subscription tags and
// keeps optional hosted values after an immutable request round trip.
func TestSubscriptionCheckoutRequestCodec(t *testing.T) {
	t.Parallel()

	request := payment.SubscriptionCheckoutRequest{
		PlanReference:  "plan-1",
		ReturnURL:      "https://shop.example/account",
		IdempotencyKey: "signup-1",
		CancelURL:      "https://shop.example/plans",
		Reference:      "signup-1",
	}

	checkRequestCodec(t, request, `{"plan_reference":"plan-1","return_url":"https://shop.example/account","cancel_url":"https://shop.example/plans","reference":"signup-1","idempotency_key":"signup-1"}`)
}

// checkRequestCodec asserts exact wire compatibility, round-trip stability, and
// atomic replacement on invalid or malformed input for every request family.
func checkRequestCodec[Request any](t *testing.T, request Request, expected string) {
	t.Helper()

	encoded, err := json.Marshal(request)

	if err != nil {
		t.Fatal(err)
	}

	if string(encoded) != expected {
		t.Fatalf("wire = %s", encoded)
	}

	var decoded Request

	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	reencoded, err := json.Marshal(decoded)

	if err != nil {
		t.Fatal(err)
	}

	if string(reencoded) != expected {
		t.Fatal("request round trip changed payload")
	}

	for _, invalid := range []string{`{}`, `null`, `{"broken":`} {
		if err := json.Unmarshal([]byte(invalid), &decoded); err == nil {
			t.Fatal("invalid request decoded")
		}

		reencoded, err := json.Marshal(decoded)

		if err != nil {
			t.Fatal(err)
		}

		if string(reencoded) != expected {
			t.Fatal("failed decode replaced request")
		}
	}
}

// TestRequestZeroValuesCannotEncode keeps private empty payloads from silently
// becoming apparently valid public JSON requests.
func TestRequestZeroValuesCannotEncode(t *testing.T) {
	t.Parallel()

	for _, request := range []any{payment.CheckoutRequest{}, payment.SubscriptionCheckoutRequest{},
		payment.CompleteCheckoutRequest{}, payment.RefundRequest{}, payment.CancelSubscriptionRequest{},
		payment.PreparePaymentRequest{}} {
		if _, err := json.Marshal(request); !errors.Is(err, payment.ErrInvalidRequest) {
			t.Fatalf("%T encoded invalid zero request: %v", request, err)
		}
	}
}

// TestInvalidRequestCannotEncode checks that an invalid request is refused by the
// encoder and that a later successful decode replaces the whole value.
func TestInvalidRequestCannotEncode(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 100, Currency: "USD"},
		ReturnURL:      "https://shop.example/paid",
		IdempotencyKey: "order-1",
		Description:    "invalid\n",
	}

	if _, err := json.Marshal(request); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatal("invalid request encoded")
	}

	if err := json.Unmarshal([]byte(`{"amount":{"amount":100,"currency":"USD"},"return_url":"https://shop.example/paid","idempotency_key":"order-2"}`), &request); err != nil {
		t.Fatal(err)
	}

	if request.Description != "" || request.Validate(t.Context()) != nil {
		t.Fatal("successful decode retained old state")
	}
}

// TestHostedCheckoutStillRejectsNativeCallbacks prevents native preparation
// support from weakening the hosted return and cancellation redirect policy.
func TestHostedCheckoutStillRejectsNativeCallbacks(t *testing.T) {
	t.Parallel()

	request := payment.CheckoutRequest{
		Amount:         payment.Money{Amount: 100, Currency: "USD"},
		ReturnURL:      "myapp:/payment",
		IdempotencyKey: "order-1",
	}

	if !errors.Is(request.Validate(t.Context()), payment.ErrInvalidRequest) {
		t.Fatal("hosted native callback accepted")
	}
}

// TestSubscriptionCheckoutReportsInvalidOptionalFields checks that optional
// subscription fields are validated, cancel URL before reference.
func TestSubscriptionCheckoutReportsInvalidOptionalFields(t *testing.T) {
	t.Parallel()

	request := payment.SubscriptionCheckoutRequest{
		PlanReference:  "plan-1",
		ReturnURL:      "https://shop.example/account",
		IdempotencyKey: "signup-1",
		CancelURL:      "https://shop.example/plans",
		Reference:      "signup-1",
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	request.CancelURL = "javascript:alert(1)"
	request.Reference = "bad\n"
	err := request.Validate(t.Context())

	if !errors.Is(err, payment.ErrInvalidRequest) || strings.Contains(err.Error(), "reference") {
		t.Fatalf("Validate = %v, want the cancel URL error first", err)
	}
}

// TestRequestJSONIsByteStable pins the exact JSON of every request type, with
// and without optional fields. Applications persist these documents for retries,
// so the bytes must never change for valid values.
func TestRequestJSONIsByteStable(t *testing.T) {
	t.Parallel()

	money := payment.Money{Amount: 2500, Currency: "USD"}
	tests := []struct {
		request any
		want    string
	}{
		{
			payment.CheckoutRequest{Amount: money, ReturnURL: "https://shop.example/paid", IdempotencyKey: "order-1"},
			`{"amount":{"amount":2500,"currency":"USD"},"return_url":"https://shop.example/paid","idempotency_key":"order-1"}`,
		},
		{
			payment.CheckoutRequest{
				Amount:         money,
				ReturnURL:      "https://shop.example/paid",
				IdempotencyKey: "order-1",
				Description:    "Book",
				CancelURL:      "https://shop.example/cancel",
				Reference:      "ref-1",
			},
			`{"amount":{"amount":2500,"currency":"USD"},"description":"Book","return_url":"https://shop.example/paid","cancel_url":"https://shop.example/cancel","reference":"ref-1","idempotency_key":"order-1"}`,
		},
		{
			payment.SubscriptionCheckoutRequest{PlanReference: "plan-1", ReturnURL: "https://shop.example/a", IdempotencyKey: "signup-1"},
			`{"plan_reference":"plan-1","return_url":"https://shop.example/a","idempotency_key":"signup-1"}`,
		},
		{
			payment.SubscriptionCheckoutRequest{
				PlanReference:  "plan-1",
				ReturnURL:      "https://shop.example/a",
				IdempotencyKey: "signup-1",
				CancelURL:      "https://shop.example/c",
				Reference:      "r",
			},
			`{"plan_reference":"plan-1","return_url":"https://shop.example/a","cancel_url":"https://shop.example/c","reference":"r","idempotency_key":"signup-1"}`,
		},
		{
			payment.PreparePaymentRequest{Amount: money, IdempotencyKey: "order-1"},
			`{"amount":{"amount":2500,"currency":"USD"},"idempotency_key":"order-1"}`,
		},
		{
			payment.PreparePaymentRequest{
				Amount:          money,
				IdempotencyKey:  "order-1",
				Description:     "d",
				Reference:       "r",
				Channel:         payment.ClientChannelIOS,
				ReturnURL:       "com.example.shop:/payment",
				DeviceReference: "dev-1",
			},
			`{"amount":{"amount":2500,"currency":"USD"},"idempotency_key":"order-1","description":"d","reference":"r","channel":"ios","return_url":"com.example.shop:/payment","device_reference":"dev-1"}`,
		},
		{
			payment.CompleteCheckoutRequest{CheckoutID: "cs_example", IdempotencyKey: "capture-1"},
			`{"checkout_id":"cs_example","idempotency_key":"capture-1"}`,
		},
		{
			payment.RefundRequest{PaymentID: "pi_example", Amount: payment.Money{Amount: 500, Currency: "USD"}, IdempotencyKey: "refund-1"},
			`{"payment_id":"pi_example","amount":{"amount":500,"currency":"USD"},"idempotency_key":"refund-1"}`,
		},
		{
			payment.CancelSubscriptionRequest{SubscriptionID: "sub_example"},
			`{"subscription_id":"sub_example"}`,
		},
		{
			payment.CancelSubscriptionRequest{SubscriptionID: "sub_example", Reason: "Customer request"},
			`{"subscription_id":"sub_example","reason":"Customer request"}`,
		},
	}

	for _, test := range tests {
		got, err := json.Marshal(test.request)

		if err != nil {
			t.Fatalf("%T: %v", test.request, err)
		}

		if string(got) != test.want {
			t.Errorf("%T JSON = %s, want %s", test.request, got, test.want)
		}
	}
}
