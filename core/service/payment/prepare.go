package payment

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ClientChannel describes the intended client platform, not a payment method.
// Empty is valid and means unspecified; other values must be known constants.
//
// Example:
//
//	var channel payment.ClientChannel = payment.ClientChannelIOS
//	_ = channel
type ClientChannel string

const (
	// ClientChannelWeb identifies a browser handoff, without promising a redirect.
	// Example: details.Channel(payment.ClientChannelWeb)
	ClientChannelWeb ClientChannel = "web"
	// ClientChannelIOS identifies an iOS SDK handoff, not Apple Pay acceptance.
	// Example: details.Channel(payment.ClientChannelIOS)
	ClientChannelIOS ClientChannel = "ios"
	// ClientChannelAndroid identifies an Android SDK handoff, not Google Pay acceptance.
	// Example: details.Channel(payment.ClientChannelAndroid)
	ClientChannelAndroid ClientChannel = "android"
)

// PreparePaymentRequest requests client-side initialization for a positive
// explicit amount, written where it is sent. It is separate from hosted checkout
// and completion, and no result or financial state is inferred from it. Its zero
// value is invalid. The client validates it before any driver runs, with the
// checks in this order deciding the first error: Amount, IdempotencyKey,
// Description, Reference, Channel, ReturnURL, DeviceReference. JSON keeps the
// existing wire shape and refuses invalid values.
//
// Example:
//
//	prepared, err := client.PreparePayment(ctx, {
//		Amount:         {Amount: 1200, Currency: "USD"},
//		IdempotencyKey: "order-1",
//		Channel:        payment.ClientChannelIOS,
//		ReturnURL:      "com.example.shop:/payment",
//	})
type PreparePaymentRequest struct {
	// Amount is the required positive integer money, never floating point.
	Amount Money `json:"amount"`

	// IdempotencyKey is the required 1-38 byte key that deduplicates this
	// preparation within provider limits.
	IdempotencyKey string `json:"idempotency_key"`

	// Description is optional provider-visible text, limited to 127 runes.
	// Controls and malformed UTF-8 are errors; do not put secrets here.
	Description string `json:"description,omitzero"`

	// Reference is optional application correlation text, at most 127 runes. It
	// is not authorization or idempotency and must contain no controls or secrets.
	Reference string `json:"reference,omitzero"`

	// Channel is the optional client platform. Empty means unspecified; unknown
	// values are errors rather than provider-specific escape hatches.
	Channel ClientChannel `json:"channel,omitzero"`

	// ReturnURL is an optional HTTPS, loopback HTTP, or syntactically valid
	// custom native callback URI. Dangerous schemes, controls, and credentials
	// are rejected. The application MUST authorize its own scheme/host allowlist
	// before sending; syntax validation cannot establish scheme registration or
	// application ownership. Hosted checkout's stricter redirect policy is
	// unchanged.
	ReturnURL string `json:"return_url,omitzero"`

	// DeviceReference is optional opaque provider risk correlation, at most 255
	// bytes without whitespace, controls, or malformed UTF-8. Empty omits it.
	// This value is not a general metadata bag, authorization, or payment
	// instrument.
	DeviceReference string `json:"device_reference,omitzero"`
}

// preparePaymentWire has PreparePaymentRequest's fields and tags but none of its
// methods, so the JSON methods cannot recurse.
type preparePaymentWire PreparePaymentRequest

// check reports the first invalid field, in the documented order, without a
// context or I/O. Values are not echoed.
func (preparePaymentRequest PreparePaymentRequest) check() error {
	return firstError(checkPositiveMoney(preparePaymentRequest.Amount),
		checkKey(preparePaymentRequest.IdempotencyKey),
		checkText(preparePaymentRequest.Description, "description", 127),
		checkText(preparePaymentRequest.Reference, "reference", 127),
		checkChannel(preparePaymentRequest.Channel),
		checkCallbackURL(preparePaymentRequest.ReturnURL),
		checkOptionalIdentity(preparePaymentRequest.DeviceReference, "device_reference"))
}

// Validate checks the context first. Cancellation never becomes an uncertain
// mutation outcome before dispatch, even when the request is also invalid. It
// then checks every field in the order [PreparePaymentRequest] documents.
//
// Example:
//
//	if err := request.Validate(ctx); err != nil {
//		return err
//	}
func (preparePaymentRequest PreparePaymentRequest) Validate(ctx context.Context) error {
	if err := CheckContext(ctx); err != nil {
		return err
	}

	return preparePaymentRequest.check()
}

// MarshalJSON emits the snake_case wire shape only for a valid request; an
// invalid one returns its validation error.
//
// Example:
//
//	data, err := json.Marshal(request)
//	if err != nil {
//		return err
//	}
//	_ = data
func (preparePaymentRequest PreparePaymentRequest) MarshalJSON() ([]byte, error) {
	if err := preparePaymentRequest.check(); err != nil {
		return nil, err
	}

	return json.Marshal(preparePaymentWire(preparePaymentRequest))
}

// UnmarshalJSON validates fresh temporary state and commits only on success.
// Errors preserve the receiver's prior value.
//
// Example:
//
//	var request payment.PreparePaymentRequest
//	if err := json.Unmarshal(data, &request); err != nil {
//		return err
//	}
func (preparePaymentRequest *PreparePaymentRequest) UnmarshalJSON(data []byte) error {
	var next PreparePaymentRequest

	if err := json.Unmarshal(data, (*preparePaymentWire)(&next)); err != nil {
		return err
	}

	if err := next.check(); err != nil {
		return err
	}

	*preparePaymentRequest = next

	return nil
}

// callbackSchemePattern follows RFC 3986 scheme syntax, not a registration
// registry. Applications must separately authorize the exact callback destination.
var callbackSchemePattern = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*$`)

// checkChannel enforces the portable platform vocabulary, including omission.
// Providers must not silently interpret unknown platforms differently.
func checkChannel(value ClientChannel) error {
	switch value {
	case "", ClientChannelWeb, ClientChannelIOS, ClientChannelAndroid:
		return nil
	default:
		return fmt.Errorf("%w: channel", ErrInvalidRequest)
	}
}

// checkOptionalIdentity permits omission while retaining the same opaque byte
// length, whitespace, control, and UTF-8 policy as provider references.
func checkOptionalIdentity(value, field string) error {
	if value == "" {
		return nil
	}

	return checkIdentity(value, field)
}

// checkCallbackURL adds native callback syntax only to preparation requests.
// Hosted HTTPS/loopback validation remains separate and is never relaxed.
func checkCallbackURL(value string) error {
	if value == "" {
		return nil
	}

	location, err := parseCallbackURL(value)

	if err != nil {
		return err
	}

	if location.Scheme == "https" || location.Scheme == "http" {
		return checkHostedURL(location)
	}

	return checkNativeCallback(location)
}

// parseCallbackURL rejects malformed UTF-8/escaping, controls, and fragments
// before credential and transport/native scheme policy is applied. It preserves
// the input string; decoded text is used only for detecting encoded controls.
func parseCallbackURL(value string) (*url.URL, error) {
	decoded, err := url.PathUnescape(value)

	if err != nil || !utf8.ValidString(decoded) {
		return nil, fmt.Errorf("%w: callback encoding", ErrInvalidRequest)
	}

	unsafe := strings.ContainsFunc(decoded, unicode.IsControl) || strings.ContainsFunc(value, unicode.IsSpace)

	if unsafe || strings.Contains(value, "#") {
		return nil, fmt.Errorf("%w: callback controls, whitespace, or fragment", ErrInvalidRequest)
	}

	location, err := url.Parse(value)

	if err != nil {
		return nil, fmt.Errorf("%w: callback syntax", ErrInvalidRequest)
	}

	return location, nil
}

// checkNativeCallback checks custom-scheme syntax and excludes executable,
// content, transport, and messaging schemes. It cannot verify app registration.
func checkNativeCallback(location *url.URL) error {
	if !callbackSchemePattern.MatchString(location.Scheme) || location.User != nil {
		return fmt.Errorf("%w: callback scheme or credentials", ErrInvalidRequest)
	}

	if location.Fragment != "" || location.String() == location.Scheme+":" {
		return fmt.Errorf("%w: callback destination", ErrInvalidRequest)
	}

	blocked := ",javascript,vbscript,data,file,content,about,blob,ftp,ftps,ws,wss,mailto,tel,sms,"

	if strings.Contains(blocked, ","+strings.ToLower(location.Scheme)+",") {
		return fmt.Errorf("%w: callback scheme", ErrInvalidRequest)
	}

	return nil
}
