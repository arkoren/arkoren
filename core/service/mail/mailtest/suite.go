package mailtest

import (
	"cmp"
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/mail"
)

// Options declares how [Run] drives the driver under test. When [Run] receives
// several literals, each non-zero field of a later one replaces the earlier
// value.
//
// Example:
//
//	mailtest.Run(t, newDriver, {
//		Concurrency: 8,
//	})
type Options struct {
	// Concurrency is how many goroutines send in parallel during the concurrency
	// check. Zero uses the default of 4; a negative value disables the check.
	Concurrency int
}

// defaultConcurrency is the number of parallel senders when Options.Concurrency
// is zero.
const defaultConcurrency = 4

// suite holds the settings and driver factory of one [Run].
type suite struct {
	// newDriver creates the driver under test.
	newDriver func(t *testing.T) mail.Driver

	// concurrency is the number of parallel senders; below one skips the check.
	concurrency int
}

// Run checks that the drivers created by newDriver follow the [mail.Driver]
// contract: they accept valid messages without modifying them, reject invalid
// messages with [mail.ErrInvalidMessage] before any I/O, honor context
// cancellation, and are safe for concurrent use. Delivery itself cannot be
// verified and is not checked.
//
// newDriver is called once per subtest and must return a driver whose backend
// accepts every valid message.
//
// # Example
//
//	func TestDriver(t *testing.T) {
//		mailtest.Run(t, func(t *testing.T) mail.Driver {
//			return mailtest.New()
//		})
//	}
func Run(t *testing.T, newDriver func(t *testing.T) mail.Driver, layers ...Options) {
	settings := options.Merge(layers)
	s := &suite{
		newDriver:   newDriver,
		concurrency: cmp.Or(settings.Concurrency, defaultConcurrency),
	}

	t.Run("AcceptsMinimalMessage", s.testAcceptsMinimalMessage)
	t.Run("AcceptsFullMessage", s.testAcceptsFullMessage)
	t.Run("AcceptsBCCOnly", s.testAcceptsBCCOnly)
	t.Run("AcceptsHTMLOnly", s.testAcceptsHTMLOnly)
	t.Run("DoesNotModifyMessage", s.testDoesNotModifyMessage)
	t.Run("RejectsInvalidMessages", s.testRejectsInvalidMessages)
	t.Run("RejectsCanceledContext", s.testRejectsCanceledContext)
	t.Run("ConcurrentSend", s.testConcurrentSend)
}

// minimalMessage returns the smallest valid message.
func minimalMessage() mail.Message {
	return {
		From: {Email: "sender@example.com"},
		To:   {{Email: "person@example.com"}},
		Text: "Hello.",
	}
}

// fullMessage returns a valid message using every field.
func fullMessage() mail.Message {
	return {
		From:    {Name: "Sender, Inc.", Email: "sender@example.com"},
		To:      {{Name: "Person", Email: "person@example.com"}},
		CC:      {{Email: "copy@example.com"}},
		BCC:     {{Email: "hidden@example.com"}},
		ReplyTo: {{Email: "reply@example.com"}},
		Subject: "Greetings é",
		Text:    "Hello.",
		HTML:    `<p>Hello.</p><img src="cid:logo">`,
		Attachments: {
			{
				Filename:    "report.txt",
				ContentType: "text/plain",
				Data:        []byte("report"),
			},
			{
				Filename:    "logo",
				ContentType: "image/png",
				Data:        []byte("image"),
				Disposition: mail.AttachmentDispositionInline,
				ContentID:   "logo",
			},
		},
	}
}

// send sends message with a fresh driver and a live context.
func (suite *suite) send(t *testing.T, message mail.Message) (mail.Receipt, error) {
	t.Helper()

	return suite.newDriver(t).Send(t.Context(), message)
}

// testAcceptsMinimalMessage verifies the smallest valid message is accepted.
func (suite *suite) testAcceptsMinimalMessage(t *testing.T) {
	if _, err := suite.send(t, minimalMessage()); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

// testAcceptsFullMessage verifies every message field is accepted.
func (suite *suite) testAcceptsFullMessage(t *testing.T) {
	if _, err := suite.send(t, fullMessage()); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

// testAcceptsBCCOnly verifies a message may have only hidden recipients.
func (suite *suite) testAcceptsBCCOnly(t *testing.T) {
	message := mail.Message{
		From: {Email: "sender@example.com"},
		BCC:  {{Email: "hidden@example.com"}},
		Text: "Hello.",
	}

	if _, err := suite.send(t, message); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

// testAcceptsHTMLOnly verifies text is not required when HTML is provided.
func (suite *suite) testAcceptsHTMLOnly(t *testing.T) {
	message := mail.Message{
		From: {Email: "sender@example.com"},
		To:   {{Email: "person@example.com"}},
		HTML: "<p>Hello.</p>",
	}

	if _, err := suite.send(t, message); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
}

// testDoesNotModifyMessage verifies Send leaves the caller's message intact.
func (suite *suite) testDoesNotModifyMessage(t *testing.T) {
	message := fullMessage()
	// want is a deep copy taken before the driver runs, so slices and attachment
	// bytes cannot share storage with the message that Send receives.
	want := fullMessage()

	if _, err := suite.send(t, message); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	if !reflect.DeepEqual(message, want) {
		t.Errorf("Send() modified the message:\n got %+v\nwant %+v", message, want)
	}
}

// testRejectsInvalidMessages verifies each invalid message fails with
// mail.ErrInvalidMessage and an empty receipt.
func (suite *suite) testRejectsInvalidMessages(t *testing.T) {
	for index, message := range invalidMessages() {
		receipt, err := suite.send(t, message)

		if !errors.Is(err, mail.ErrInvalidMessage) {
			t.Fatalf("message %d: Send() error = %v, want ErrInvalidMessage", index, err)
		}

		if receipt != (mail.Receipt{}) {
			t.Errorf("message %d: Send() receipt = %+v, want zero", index, receipt)
		}
	}
}

// invalidMessages exercises required declarations and every validation class.
// All values must fail with the same portable error and empty receipt.
func invalidMessages() []mail.Message {
	// with returns a valid message changed by edit, so each fixture's single
	// defect is the only reason it can be rejected.
	with := func(edit func(*mail.Message)) mail.Message {
		message := minimalMessage()
		edit(&message)

		return message
	}
	attachment := func(edit func(*mail.Attachment)) mail.Message {
		file := mail.Attachment{Filename: "report", ContentType: "text/plain", Data: []byte("report")}
		edit(&file)

		return with(func(message *mail.Message) { message.Attachments = []mail.Attachment{file} })
	}

	return []mail.Message{
		{},
		with(func(message *mail.Message) { message.From = mail.Address{} }),
		with(func(message *mail.Message) { message.To = nil }),
		with(func(message *mail.Message) { message.To = []mail.Address{{Email: "nope"}} }),
		with(func(message *mail.Message) { message.CC = []mail.Address{{Email: "nope"}} }),
		with(func(message *mail.Message) { message.BCC = []mail.Address{{Email: "nope"}} }),
		with(func(message *mail.Message) { message.To = []mail.Address{{}} }),
		with(func(message *mail.Message) { message.Text = "" }),
		with(func(message *mail.Message) { message.From = mail.Address{Email: "not-an-address"} }),
		with(func(message *mail.Message) {
			message.From = mail.Address{Name: "a\r\nBcc: x@example.com", Email: "sender@example.com"}
		}),
		with(func(message *mail.Message) { message.ReplyTo = []mail.Address{{Email: "nope"}} }),
		with(func(message *mail.Message) { message.Subject = "a\r\nBcc: x@example.com" }),
		attachment(func(file *mail.Attachment) { file.Data = nil }),
		attachment(func(file *mail.Attachment) { file.Filename = "" }),
		attachment(func(file *mail.Attachment) { file.ContentType = "text/" }),
		attachment(func(file *mail.Attachment) { file.Disposition = mail.AttachmentDispositionInline }),
		attachment(func(file *mail.Attachment) { file.ContentID = "x" }),
		attachment(func(file *mail.Attachment) { file.Disposition = "invalid" }),
	}
}

// testRejectsCanceledContext verifies a done context fails the send with the
// context error.
func (suite *suite) testRejectsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := suite.newDriver(t).Send(ctx, minimalMessage())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Send() error = %v, want context.Canceled", err)
	}
}

// testConcurrentSend verifies one driver serves parallel senders.
func (suite *suite) testConcurrentSend(t *testing.T) {
	if suite.concurrency < 1 {
		t.Skip("concurrency check disabled")
	}

	driver := suite.newDriver(t)
	errs := make(chan error, suite.concurrency)

	var group sync.WaitGroup

	for range suite.concurrency {
		group.Go(func() {
			_, err := driver.Send(t.Context(), fullMessage())
			errs <- err
		})
	}

	group.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Errorf("Send() error = %v", err)
		}
	}
}
