package mail

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Message is one transactional email, written where it is sent. It is a plain
// value: build it as a literal and pass it to [Mailer.Send], or return it from a
// function with `return {To: ..., Text: ...}`. Nothing is validated until it is
// sent, so a literal that is never sent costs nothing.
//
// At least one address across To, CC and BCC and at least one of Text and HTML
// are required, and the sender must be known by the time a driver receives the
// message, either from From or from the [Options] of the [Mailer]. [Mailer.Send]
// takes a deep, detached copy first and validates that copy before any driver
// runs, so changing the slices, maps or attachment bytes of the original
// afterwards cannot affect a driver, an event or a fake that retained the
// message. The caller's value is never modified, defaults included.
//
// Validation errors wrap [ErrInvalidMessage] and never include address, subject
// or body values. [Message.Validate] runs the same checks without I/O, and
// [Message.Clone] makes the detached copy for code that retains messages.
//
// Example:
//
//	receipt, err := mailer.Send(ctx, {
//		To:      {{Name: "Ada", Email: "ada@example.com"}},
//		Subject: "Welcome to Acme",
//		Text:    "Your account is ready.",
//	})
//	if err != nil {
//		return err
//	}
//	_ = receipt.ID
type Message struct {
	// From is the explicit sender. Empty leaves the sender to the [Options.From]
	// default that [Mailer.Send] applies; a direct driver call needs it set.
	From Address

	// To lists the primary recipients.
	To []Address

	// CC lists visible carbon-copy recipients, independently of To.
	CC []Address

	// BCC lists hidden recipients, never exposed in visible MIME headers. A
	// message may have only BCC recipients.
	BCC []Address

	// ReplyTo lists the reply destinations. Empty allows the [Options.ReplyTo]
	// defaults of the mailer.
	ReplyTo []Address

	// Subject is the optional single-line subject. Empty is valid; CR or LF is
	// invalid, to prevent injection into message headers. No provider length
	// limit is imposed here. EncodeMIME rejects a physical header line over 998
	// bytes if encoded-word folding cannot fit it; it never truncates.
	Subject string

	// Text is the plain-text representation; empty is valid when HTML is set.
	// Neither representation is generated from the other.
	Text string

	// HTML is the HTML representation; empty is valid when Text is set.
	HTML string

	// Attachments lists the attachments. Invalid MIME metadata or empty data
	// is an error; empty means no attachments.
	Attachments []Attachment
}

// Validate checks the message and its sender without I/O, in a fixed order that
// decides which error is reported first: recipients (To, CC, BCC, with a missing
// recipient reported before a malformed one), body, From if set, Subject, ReplyTo,
// Attachments, and finally that a sender is present. Errors wrap
// [ErrInvalidMessage] and never include an address or any other input value.
//
// [Mailer.Send] validates after applying its defaults, so a message without From
// is valid there when the mailer has one. Drivers, fakes and [EncodeMIME] require
// the completed message; see [CheckSend].
//
// Example:
//
//	message := mail.Message{
//		From: mail.Address{Email: "sender@example.com"},
//		To:   {{Email: "person@example.com"}},
//		Text: "Hello.",
//	}
//	if err := message.Validate(); err != nil {
//		return err
//	}
func (message Message) Validate() error {
	if len(message.To)+len(message.CC)+len(message.BCC) == 0 {
		return fmt.Errorf("%w: at least one recipient is required", ErrInvalidMessage)
	}

	for _, addresses := range [][]Address{message.To, message.CC, message.BCC} {
		if err := validateAddresses(addresses, "recipient"); err != nil {
			return err
		}
	}

	if message.Text == "" && message.HTML == "" {
		return fmt.Errorf("%w: a text or HTML body is required", ErrInvalidMessage)
	}

	if message.From != (Address{}) {
		if err := validateAddresses([]Address{message.From}, "from address"); err != nil {
			return err
		}
	}

	if strings.ContainsAny(message.Subject, "\r\n") {
		return fmt.Errorf("%w: subject contains a line break", ErrInvalidMessage)
	}

	if err := validateAddresses(message.ReplyTo, "reply-to address"); err != nil {
		return err
	}

	for _, attachment := range message.Attachments {
		if err := validateAttachment(attachment); err != nil {
			return fmt.Errorf("%w: invalid attachment: %w", ErrInvalidMessage, err)
		}
	}

	return validateAddresses([]Address{message.From}, "from address")
}

// Clone returns a deep copy that shares no slice or byte storage with message:
// the recipient lists, the reply-to list, the attachment records and every
// attachment payload are copied, and an empty attachment disposition is
// normalized to [AttachmentDispositionAttachment] on the copy. The receiver is
// unchanged. [Mailer.Send] clones before validating; fakes and drivers that
// retain a message past the call should store a clone.
//
// Example:
//
//	retained := message.Clone()
//	message.To[0].Email = "other@example.com" // retained is unaffected
//	_ = retained
func (message Message) Clone() Message {
	message.To = slices.Clone(message.To)
	message.CC = slices.Clone(message.CC)
	message.BCC = slices.Clone(message.BCC)
	message.ReplyTo = slices.Clone(message.ReplyTo)
	message.Attachments = cloneAttachments(message.Attachments)

	return message
}

// validateAddresses supplies a portable domain error with the address role, but
// never includes an address value in the error message.
func validateAddresses(addresses []Address, role string) error {
	for _, address := range addresses {
		if err := validateAddress(address); err != nil {
			return fmt.Errorf("%w: invalid %s: %w", ErrInvalidMessage, role, err)
		}
	}

	return nil
}

// cloneAttachments copies the records and their payloads for [Message.Clone].
// Strings require no additional copying. Empty dispositions normalize to
// downloadable attachments on the copied records.
func cloneAttachments(attachments []Attachment) []Attachment {
	result := slices.Clone(attachments)

	for index := range result {
		result[index].Data = slices.Clone(result[index].Data)
		result[index].Disposition = cmp.Or(result[index].Disposition, AttachmentDispositionAttachment)
	}

	return result
}
