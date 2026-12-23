package payment_test

import (
	"errors"
	"strings"
	"testing"

	"arkoren.dev/core/service/payment"
)

func TestCompleteCheckoutRequiresKey(t *testing.T) {
	t.Parallel()

	request := payment.CompleteCheckoutRequest{
		CheckoutID:     "cs_example",
		IdempotencyKey: "complete-123",
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	request = payment.CompleteCheckoutRequest{
		CheckoutID:     request.CheckoutID,
		IdempotencyKey: "",
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

func TestRefundRequiresPositiveExplicitAmount(t *testing.T) {
	t.Parallel()

	request := payment.RefundRequest{
		PaymentID:      "pi_example",
		Amount:         payment.Money{Amount: 500, Currency: "USD"},
		IdempotencyKey: "refund-123",
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	amount := request.Amount
	amount.Amount = 0

	if request.Amount.Amount != 500 {
		t.Fatal("getter aliased Money")
	}

	request = payment.RefundRequest{
		PaymentID:      request.PaymentID,
		Amount:         amount,
		IdempotencyKey: request.IdempotencyKey,
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

func TestCancelSubscriptionReasonLimit(t *testing.T) {
	t.Parallel()

	request := payment.CancelSubscriptionRequest{
		SubscriptionID: "sub_example",
		Reason:         strings.Repeat("é", 128),
	}

	if err := request.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}

	request = payment.CancelSubscriptionRequest{
		SubscriptionID: request.SubscriptionID,
		Reason:         strings.Repeat("é", 129),
	}

	if err := request.Validate(t.Context()); !errors.Is(err, payment.ErrInvalidRequest) {
		t.Fatalf("Validate = %v", err)
	}
}

// TestCompleteCheckoutRequestCodec preserves the existing explicit-completion
// JSON shape without an exported request DTO or mutable fields.
func TestCompleteCheckoutRequestCodec(t *testing.T) {
	t.Parallel()

	checkRequestCodec(t, payment.CompleteCheckoutRequest{
		CheckoutID:     "cs_1",
		IdempotencyKey: "capture-1",
	},
		`{"checkout_id":"cs_1","idempotency_key":"capture-1"}`)
}

// TestRefundRequestCodec preserves exact minor units and existing refund tags.
// There is no conversion to floats or implicit full-refund encoding.
func TestRefundRequestCodec(t *testing.T) {
	t.Parallel()

	checkRequestCodec(t, payment.RefundRequest{
		PaymentID:      "pi_1",
		Amount:         payment.Money{Amount: 100, Currency: "USD"},
		IdempotencyKey: "refund-1",
	},
		`{"payment_id":"pi_1","amount":{"amount":100,"currency":"USD"},"idempotency_key":"refund-1"}`)
}

// TestCancelSubscriptionRequestCodec preserves the immediate-cancellation shape
// and provider-visible reason, without introducing scheduled cancellation.
func TestCancelSubscriptionRequestCodec(t *testing.T) {
	t.Parallel()

	request := payment.CancelSubscriptionRequest{
		SubscriptionID: "sub_1",
		Reason:         "Customer request",
	}

	checkRequestCodec(t, request, `{"subscription_id":"sub_1","reason":"Customer request"}`)
}

// TestCancellationReasonIsCheckedAfterIdentity checks that an invalid identity
// is reported ahead of an invalid reason, and that a reason alone is also caught.
func TestCancellationReasonIsCheckedAfterIdentity(t *testing.T) {
	t.Parallel()

	request := payment.CancelSubscriptionRequest{
		Reason: "invalid\n",
	}
	err := request.Validate(t.Context())

	if !errors.Is(err, payment.ErrInvalidRequest) || !strings.Contains(err.Error(), "subscription_id") {
		t.Fatalf("Validate = %v, want the identity error first", err)
	}

	request.SubscriptionID = "sub_example"
	err = request.Validate(t.Context())

	if !errors.Is(err, payment.ErrInvalidRequest) || !strings.Contains(err.Error(), "reason") {
		t.Fatalf("Validate = %v, want the reason error", err)
	}
}
