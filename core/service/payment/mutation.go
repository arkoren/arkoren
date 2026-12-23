package payment

import (
	"context"
	"encoding/json/v2"
)

// CompleteCheckoutRequest identifies an explicit completion attempt, written
// where it is sent. It cannot establish approval; the zero request is invalid.
// The client validates CheckoutID, then IdempotencyKey, before any driver runs.
// JSON uses the existing tags and refuses invalid values.
//
// Example:
//
//	checkout, err := client.CompleteCheckout(ctx, {
//		CheckoutID:     "cs_example",
//		IdempotencyKey: "capture-1",
//	})
type CompleteCheckoutRequest struct {
	// CheckoutID identifies the hosted checkout within the same driver. It is
	// opaque, not a payment identity, and must not be used to infer success.
	CheckoutID CheckoutID `json:"checkout_id"`

	// IdempotencyKey deduplicates completion, not approval creation. Reuse it
	// only for the same request within provider retention limits.
	IdempotencyKey string `json:"idempotency_key"`
}

// completeCheckoutWire has CompleteCheckoutRequest's fields and tags but none of
// its methods, so the JSON methods cannot recurse.
type completeCheckoutWire CompleteCheckoutRequest

// check validates identity and key without a context or I/O, reporting domain
// errors under ErrInvalidRequest and performing no approval-state lookup.
func (completeCheckoutRequest CompleteCheckoutRequest) check() error {
	return firstError(checkIdentity(string(completeCheckoutRequest.CheckoutID), "checkout_id"),
		checkKey(completeCheckoutRequest.IdempotencyKey))
}

// Validate checks the context first, then the identity and key. Provider
// approval requirements remain the driver's responsibility after this pure
// preflight check.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (completeCheckoutRequest CompleteCheckoutRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return completeCheckoutRequest.check()
}

// MarshalJSON encodes only valid completion requests with the existing tags; an
// invalid one returns its validation error.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (completeCheckoutRequest CompleteCheckoutRequest) MarshalJSON() ([]byte, error) {
	if err := completeCheckoutRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(completeCheckoutWire(completeCheckoutRequest))
}

// UnmarshalJSON validates temporary state before replacing the request. Failed
// input never partially overwrites a previously valid completion request.
//
// Example:
//
//	var request payment.CompleteCheckoutRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (completeCheckoutRequest *CompleteCheckoutRequest) UnmarshalJSON(data []byte) error {
	var next CompleteCheckoutRequest

	if err := json.Unmarshal(data, (*completeCheckoutWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*completeCheckoutRequest = next

	return nil
}

// RefundRequest requests a positive explicit refund, written where it is sent.
// Zero never means a full refund; the provider enforces the remaining balance
// and currency agreement. The client validates PaymentID, Amount, then
// IdempotencyKey before any driver runs. JSON uses the existing tags and refuses
// invalid values, so a zero-amount full refund can never be encoded.
//
// Example:
//
//	refund, err := client.RefundPayment(ctx, {
//		PaymentID:      "pi_example",
//		Amount:         {Amount: 500, Currency: "USD"},
//		IdempotencyKey: "refund-1",
//	})
type RefundRequest struct {
	// PaymentID identifies the original refundable money movement. It does not
	// identify a checkout and does not guarantee a refundable balance.
	PaymentID ID `json:"payment_id"`

	// Amount is an explicit positive amount in the original currency. Zero is
	// invalid here even though it is valid in a general Money observation.
	Amount Money `json:"amount"`

	// IdempotencyKey identifies the refund, not the original payment. Reuse with
	// a different amount is invalid even when the provider retains the original.
	IdempotencyKey string `json:"idempotency_key"`
}

// refundWire has RefundRequest's fields and tags but none of its methods, so the
// JSON methods cannot recurse.
type refundWire RefundRequest

// check validates identity, positive money and key without a context or I/O. It
// cannot check provider balance and never performs an implicit full refund.
func (refundRequest RefundRequest) check() error {
	return firstError(checkIdentity(string(refundRequest.PaymentID), "payment_id"),
		checkPositiveMoney(refundRequest.Amount), checkKey(refundRequest.IdempotencyKey))
}

// Validate checks the context first, preserving context failures before domain
// errors. Provider balance checks occur only after portable validation succeeds.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (refundRequest RefundRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return refundRequest.check()
}

// MarshalJSON preserves the refund wire shape and rejects invalid values; in
// particular it cannot encode an implicit zero-amount full refund.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (refundRequest RefundRequest) MarshalJSON() ([]byte, error) {
	if err := refundRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(refundWire(refundRequest))
}

// UnmarshalJSON validates fresh state and commits only on success. Malformed or
// invalid input leaves the original request unchanged.
//
// Example:
//
//	var request payment.RefundRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (refundRequest *RefundRequest) UnmarshalJSON(data []byte) error {
	var next RefundRequest

	if err := json.Unmarshal(data, (*refundWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*refundRequest = next

	return nil
}

// CancelSubscriptionRequest requests immediate cancellation without refunds or
// proration, written where it is sent. There is no scheduled end-of-period or
// hidden refund setting; the zero request is invalid. The client validates
// SubscriptionID, then Reason, before any driver runs. JSON uses the existing
// tags, omits an empty reason and refuses invalid values.
//
// Example:
//
//	err := client.CancelSubscription(ctx, {
//		SubscriptionID: "sub_example",
//		Reason:         "Customer request",
//	})
type CancelSubscriptionRequest struct {
	// SubscriptionID identifies the subscription to cancel, not its plan. It is
	// opaque and does not prove that cancellation is currently allowed.
	SubscriptionID SubscriptionID `json:"subscription_id"`

	// Reason is optional provider-visible text, at most 128 runes with no
	// controls. Empty means no reason; none is fabricated.
	Reason string `json:"reason,omitzero"`
}

// cancelSubscriptionWire has CancelSubscriptionRequest's fields and tags but none
// of its methods, so the JSON methods cannot recurse.
type cancelSubscriptionWire CancelSubscriptionRequest

// check validates the identity and reason without a context or I/O. It does not
// infer lifecycle, calculate proration or issue refunds.
func (cancelSubscriptionRequest CancelSubscriptionRequest) check() error {
	return firstError(checkIdentity(string(cancelSubscriptionRequest.SubscriptionID), "subscription_id"),
		checkText(cancelSubscriptionRequest.Reason, "reason", 128))
}

// Validate checks the context first, so an expired operation never reaches the
// driver even if the request also contains invalid input, then the fields.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (cancelSubscriptionRequest CancelSubscriptionRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return cancelSubscriptionRequest.check()
}

// MarshalJSON preserves the cancellation tags and omits an empty reason. An
// invalid request returns its validation error rather than being serialized.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (cancelSubscriptionRequest CancelSubscriptionRequest) MarshalJSON() ([]byte, error) {
	if err := cancelSubscriptionRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(cancelSubscriptionWire(cancelSubscriptionRequest))
}

// UnmarshalJSON validates a fresh temporary value before replacing the receiver.
// A failure leaves the previous value untouched.
//
// Example:
//
//	var request payment.CancelSubscriptionRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (cancelSubscriptionRequest *CancelSubscriptionRequest) UnmarshalJSON(data []byte) error {
	var next CancelSubscriptionRequest

	if err := json.Unmarshal(data, (*cancelSubscriptionWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*cancelSubscriptionRequest = next

	return nil
}
