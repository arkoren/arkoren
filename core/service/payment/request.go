package payment

import (
	"context"
	"encoding/json/v2"
)

// CheckoutRequest is a hosted approval request, written where it is sent:
//
//	checkout, err := client.CreateCheckout(ctx, {
//		Amount:         {Amount: 2500, Currency: "USD"},
//		ReturnURL:      "https://shop.example/paid",
//		IdempotencyKey: "order-1",
//	})
//
// It is a plain value with no constructor; its zero value is invalid. The client
// validates it, with every error wrapping [ErrInvalidRequest] (or
// [ErrUnsupported] for an unsupported currency) and disclosing no input values,
// before any driver runs. The checks run in this order, which decides the first
// error: Amount, IdempotencyKey, ReturnURL, Description, CancelURL, Reference.
//
// JSON preserves the hosted wire shape byte for byte and, because applications
// persist requests for retries, refuses to encode or decode an invalid value.
// The field order below is the wire order.
//
// Example:
//
//	request := payment.CheckoutRequest{
//		Amount:         payment.Money{Amount: 2500, Currency: "USD"},
//		ReturnURL:      "https://shop.example/paid",
//		IdempotencyKey: "order-1",
//	}
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
type CheckoutRequest struct {
	// Amount is the required positive integer money in reviewed currency minor
	// units, kept exactly as supplied without normalization.
	Amount Money `json:"amount"`

	// Description is optional provider-visible text, at most 127 runes and
	// without controls. Empty means no description.
	Description string `json:"description,omitzero"`

	// ReturnURL is the required hosted return location. It must be HTTPS, or
	// loopback HTTP for local development, and is kept verbatim, preserving the
	// literal {CHECKOUT_SESSION_ID} placeholder that hosted providers support.
	ReturnURL string `json:"return_url"`

	// CancelURL is the optional hosted cancellation location. Empty omits it
	// (providers can require a nonempty value); nonempty input follows the
	// ReturnURL policy and never allows native schemes.
	CancelURL string `json:"cancel_url,omitzero"`

	// Reference is optional application correlation text, at most 127 runes
	// without controls or secrets. It is not an idempotency key.
	Reference string `json:"reference,omitzero"`

	// IdempotencyKey is the required 1-38 byte provider-common mutation key.
	// Reuse it only for the same request within the provider's account scope and
	// retention period.
	IdempotencyKey string `json:"idempotency_key"`
}

// checkoutWire has CheckoutRequest's fields and tags but none of its methods, so
// the JSON methods can encode and decode the struct without recursing.
type checkoutWire CheckoutRequest

// check reports the first invalid field, in the documented order, without a
// context or I/O. Diagnostics disclose no input values.
func (checkoutRequest CheckoutRequest) check() error {
	return firstError(checkPositiveMoney(checkoutRequest.Amount),
		checkKey(checkoutRequest.IdempotencyKey),
		checkReturnURL(checkoutRequest.ReturnURL),
		checkText(checkoutRequest.Description, "description", 127),
		checkOptionalHostedURL(checkoutRequest.CancelURL),
		checkText(checkoutRequest.Reference, "reference", 127))
}

// Validate checks the context first, preserving cancellation before domain
// errors or dispatch, then every field in the order [CheckoutRequest] documents.
// It performs no provider or lifecycle lookup; [Client.CreateCheckout] and
// direct drivers call it before any I/O.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (checkoutRequest CheckoutRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return checkoutRequest.check()
}

// MarshalJSON emits the snake_case hosted shape only for a valid request; an
// invalid one returns its validation error instead of being serialized.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (checkoutRequest CheckoutRequest) MarshalJSON() ([]byte, error) {
	if err := checkoutRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(checkoutWire(checkoutRequest))
}

// UnmarshalJSON decodes into fresh state, validates it and replaces the receiver
// only on success; a failed decode leaves the previous value untouched.
//
// Example:
//
//	var request payment.CheckoutRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (checkoutRequest *CheckoutRequest) UnmarshalJSON(data []byte) error {
	var next CheckoutRequest

	if err := json.Unmarshal(data, (*checkoutWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*checkoutRequest = next

	return nil
}

// firstError preserves construction precedence without joining diagnostics.
// Callers supply pure validation results which never disclose input values.
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}

	return nil
}

// checkOptionalHostedURL handles omission without weakening the required hosted
// URL validator. This policy deliberately excludes native callback schemes.
func checkOptionalHostedURL(value string) error {
	if value == "" {
		return nil
	}

	return checkURL(value)
}

// SubscriptionCheckoutRequest is an approval request for an existing provider
// plan, written where it is sent. It creates no catalog, invoice or entitlement;
// its zero value is invalid. The client validates it before any driver runs, with
// the checks in this order deciding the first error: PlanReference,
// IdempotencyKey, ReturnURL, CancelURL, Reference. JSON keeps the hosted
// subscription wire shape byte for byte and refuses invalid values.
//
// Example:
//
//	checkout, err := client.CreateSubscriptionCheckout(ctx, {
//		PlanReference:  "price_monthly",
//		ReturnURL:      "https://shop.example/account",
//		IdempotencyKey: "signup-1",
//	})
type SubscriptionCheckoutRequest struct {
	// PlanReference identifies an existing provider plan: nonempty, at most 255
	// bytes, without whitespace or controls. It is not an application plan name
	// and does not establish that the plan exists.
	PlanReference string `json:"plan_reference"`

	// ReturnURL is the required hosted return location, HTTPS or loopback HTTP,
	// kept verbatim including literal checkout-session placeholders.
	ReturnURL string `json:"return_url"`

	// CancelURL is the optional hosted cancellation location. Empty omits it,
	// without deriving a default from ReturnURL; nonempty input requires HTTPS or
	// loopback HTTP.
	CancelURL string `json:"cancel_url,omitzero"`

	// Reference is optional application correlation text, at most 127 runes with
	// no controls. Do not include credentials or sensitive customer data.
	Reference string `json:"reference,omitzero"`

	// IdempotencyKey is the required 1-38 byte key for this approval mutation,
	// not for cancellation. Its scope and retention are provider-bounded.
	IdempotencyKey string `json:"idempotency_key"`
}

// subscriptionCheckoutWire has SubscriptionCheckoutRequest's fields and tags but
// none of its methods, so the JSON methods cannot recurse.
type subscriptionCheckoutWire SubscriptionCheckoutRequest

// check reports the first invalid field in the documented order, without a
// context or I/O. It never checks that the provider plan exists.
func (subscriptionCheckoutRequest SubscriptionCheckoutRequest) check() error {
	return firstError(checkIdentity(subscriptionCheckoutRequest.PlanReference, "plan_reference"),
		checkKey(subscriptionCheckoutRequest.IdempotencyKey),
		checkReturnURL(subscriptionCheckoutRequest.ReturnURL),
		checkOptionalHostedURL(subscriptionCheckoutRequest.CancelURL),
		checkText(subscriptionCheckoutRequest.Reference, "reference", 127))
}

// Validate checks the context first, so cancellation wins over request errors
// without provider I/O or side effects, then every field in the order
// [SubscriptionCheckoutRequest] documents.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (subscriptionCheckoutRequest SubscriptionCheckoutRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return subscriptionCheckoutRequest.check()
}

// MarshalJSON preserves the hosted subscription wire shape. An invalid request
// returns its validation error rather than being serialized.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (subscriptionCheckoutRequest SubscriptionCheckoutRequest) MarshalJSON() ([]byte, error) {
	if err := subscriptionCheckoutRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(subscriptionCheckoutWire(subscriptionCheckoutRequest))
}

// UnmarshalJSON decodes and validates fresh state before replacing the receiver.
// Errors leave it unchanged, including on partial or malformed input.
//
// Example:
//
//	var request payment.SubscriptionCheckoutRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (subscriptionCheckoutRequest *SubscriptionCheckoutRequest) UnmarshalJSON(data []byte) error {
	var next SubscriptionCheckoutRequest

	if err := json.Unmarshal(data, (*subscriptionCheckoutWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*subscriptionCheckoutRequest = next

	return nil
}
