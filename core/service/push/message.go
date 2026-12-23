package push

import (
	"fmt"
	"maps"
	"time"
	"unicode/utf8"
)

// Message is one push notification, written where it is sent. It is a plain
// value: build it as a literal and pass it to [Sender.Send]; nothing is
// validated until then. To and Title are required.
//
// [Sender.Send] takes a deep, detached copy of the message (the Data map)
// before validating it, so later changes by the caller cannot affect a driver,
// an event or a fake that retained it. The caller's value is never modified.
// A driver receives that copy with TTL cleared: the retention it must apply is
// the resolved [SendConfig.TTL], never the facade request in [Message.TTL].
// Validation errors wrap [ErrInvalidMessage] and never include application
// content, tokens or endpoints.
//
// Example:
//
//	receipt, err := sender.Send(ctx, {
//		To:    push.Token("device-registration"),
//		Title: "Order ready",
//		Body:  "Collect your order.",
//		Data:  map[string]string{"order": "42"},
//	})
//	if err != nil {
//		return err
//	}
//	_ = receipt.ID
type Message struct {
	// To is the required destination: a [Subscription] or [Token] value.
	// Pointers, typed nil pointers and embedded foreign variants are rejected.
	To Recipient

	// Title is the required nonempty UTF-8 title. It contains application
	// content and must not enter telemetry.
	Title string

	// Body is optional UTF-8 body text. Empty omits it; invalid UTF-8 is an
	// error.
	Body string

	// Data is optional metadata. Keys and values must be valid UTF-8;
	// driver-specific reserved keys and encoded size limits are checked by the
	// configured driver. [Sender.Send] copies the map.
	Data map[string]string

	// TTL selects retention for this send, as seen by [Sender.Send]: zero
	// inherits the sender's configured default, positive overrides it, and
	// negative requests no-store. No global maximum or precision limit is
	// imposed here; a driver may reject a policy it cannot represent safely.
	// Drivers never read it; they receive the resolved [SendConfig.TTL].
	TTL time.Duration
}

// Validate reports the first portable declaration error without I/O, in the
// order recipient, title, body, data; errors wrap [ErrInvalidMessage]. The zero
// Message is invalid. [Message.TTL] is a policy, not a validated field, so any
// value passes. Drivers add their own capability and encoded-payload checks
// after [CheckSend].
//
// Example:
//
//	message := push.Message{
//		To:    push.Token("device-registration"),
//		Title: "Ready",
//	}
//	if err := message.Validate(); err != nil {
//		return err
//	}
func (message Message) Validate() error {
	if err := checkRecipient(message.To); err != nil {
		return err
	}

	if err := checkTitle(message.Title); err != nil {
		return err
	}

	if !utf8.ValidString(message.Body) {
		return fmt.Errorf("%w: body must be valid UTF-8", ErrInvalidMessage)
	}

	return checkData(message.Data)
}

// Clone returns a copy that shares no map storage with message. The recipient
// is a value variant and needs no copying. [Sender.Send] clones before
// validating; fakes and drivers that retain a message past the call should
// store a clone.
//
// Example:
//
//	retained := message.Clone()
//	message.Data["order"] = "43" // retained is unaffected
//	_ = retained
func (message Message) Clone() Message {
	message.Data = maps.Clone(message.Data)

	return message
}

// checkTitle enforces only required UTF-8 text, not vendor-specific limits.
// Error details never interpolate application content.
func checkTitle(title string) error {
	if title == "" || !utf8.ValidString(title) {
		return fmt.Errorf("%w: title must be nonempty UTF-8", ErrInvalidMessage)
	}

	return nil
}

// checkData rejects malformed UTF-8 without imposing a provider's reserved
// keys or size limit. Empty metadata and empty UTF-8 strings are portable.
func checkData(data map[string]string) error {
	for key, value := range data {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			return fmt.Errorf("%w: metadata must be valid UTF-8", ErrInvalidMessage)
		}
	}

	return nil
}
