// Package mail provides portable transactional email submission and MIME encoding.
//
// # Messages
//
// [Message] is a plain struct with exported fields From, To, CC, BCC, ReplyTo,
// Subject, Text, HTML and Attachments. Write it where it is sent: it is not a
// component, so there is no constructor. At least one recipient across To, CC
// and BCC and one text or HTML representation are required. An omitted From is
// valid in [Mailer.Send] because the mailer supplies its default;
// [Message.Validate], [CheckSend] and [EncodeMIME] require the completed sender.
// Validation errors wrap [ErrInvalidMessage] and never include input values.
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
//
// A function that builds a message returns it as a literal:
//
//	func welcome(user User) mail.Message {
//		return {
//			To:   {{Email: user.Email}},
//			Text: "Your account is ready.",
//		}
//	}
//
// Send takes a deep, detached copy of the message (address lists, attachment
// records and bytes), applies the mailer defaults to that copy and validates it
// before any driver runs, so later changes by the caller cannot affect a driver,
// an event or a fake that retained it. The caller's message is never modified.
// Drivers keep BCC destinations out of visible headers.
//
// # MIME encoding
//
// [EncodeMIME] serializes a message with a completed sender without applying
// mailer defaults. Attachment ContentType accepts media-type parameters, such
// as "text/plain; charset=UTF-8"; encoding preserves them except that Filename
// overrides any supplied "name" parameter and sets the disposition's filename.
// An empty ContentType is invalid, not an implicit application/octet-stream.
// Metadata that cannot be formatted as MIME returns an error wrapping
// [ErrInvalidMessage] and no encoded bytes. SMTP and SES drivers use this
// encoder; other provider mappings can have different attachment limits.
// Related multipart containers declare the actual root type: text/plain,
// text/html, or multipart/alternative for dual bodies, including nested containers.
// Every encoded physical line is limited to 998 bytes excluding CRLF. Existing
// encoded-word and recipient-list folding is retained; lines that still exceed
// the limit return ErrInvalidMessage and no partial bytes. Caller text, names,
// and attachment metadata are not truncated or rewritten to force acceptance.
// Supplied Message-IDs must use the uncommented, unfolded modern RFC 5322 form
// described by EncodeMIME and are preserved verbatim. NewMessageID validates its
// domain syntax and formats raw IPv6 addresses as [IPv6:address]. Neither API
// establishes domain ownership or provider acceptance.
// See [EncodeMIME] for an example.
//
// # Telemetry
//
// With [Options.Telemetry], or [telemetry.Default] when it is not set, each
// [Mailer.Send] with a nonnil context emits a client span "mail send" with
// recipient and attachment counts, and the arkoren.mail.operations and
// arkoren.mail.operation.duration metrics, for every driver. These count
// attempts, not confirmed acceptances. A driver panic still ends the mailer's
// own span and records the attempt, without ending the caller's span or
// recording the panic value. A panic alone sets neither error.type nor an error
// status. Addresses, subject, body, attachments, headers and receipts are never
// recorded. Disabled telemetry costs nothing.
//
//	mailer := mail.New(driver, {
//		Telemetry: app.Telemetry(),
//	})
//
// # Events
//
// With [Options.Events], [Mailer.Send] publishes [Sent] ("mail.sent") with the
// receipt after driver acceptance, or [Failed] ("mail.failed") with a bounded
// class for a returned validation or driver error. A nil context fails before
// telemetry or events. Send's returned error preserves the original causes.
// A driver panic propagates unchanged and publishes neither event; it is not
// converted into a returned error. Failure payloads contain only counts and
// [FailedEvent.ErrorClass], never diagnostic text, addresses, or message content.
// Classification does not establish whether a provider accepted a submission.
//
//	mailer := mail.New(driver, {
//		Events: app.Events(),
//	})
//
// New takes optional Options literals for From, ReplyTo, Telemetry and Events;
// later literals replace earlier fields, ReplyTo as a whole list that is
// copied at construction. Mailer.Config reports copied defaults, not a
// construction input. Drivers and reporting services remain shared dependencies.
package mail
