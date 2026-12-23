package mail_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/mail/mailtest"
)

// valid returns a complete message that passes Validate.
func valid() mail.Message {
	return {
		From: {Email: "sender@example.com"},
		To:   {{Email: "person@example.com"}},
		Text: "Hello.",
	}
}

// TestMessageValidateOrder verifies the documented first-error order: each case
// has a defect that must be reported ahead of every later one.
func TestMessageValidateOrder(t *testing.T) {
	t.Parallel()

	invalid := []mail.Address{{Email: "invalid"}}
	tests := []struct {
		name    string
		message mail.Message
		want    string
	}{
		{
			name: "missing recipients before body and options",
			message: {
				Subject: "bad\r\nsubject",
				From:    {Email: "invalid"},
			},
			want: "at least one recipient",
		},
		{
			name:    "recipient address before body",
			message: {To: invalid},
			want:    "recipient",
		},
		{
			name: "body before optional settings",
			message: {
				To:   {{Email: "person@example.com"}},
				From: {Email: "invalid"},
			},
			want: "body",
		},
		{
			name: "from before subject",
			message: {
				To:      {{Email: "person@example.com"}},
				Text:    "Hello.",
				From:    {Email: "invalid"},
				Subject: "bad\r\nsubject",
			},
			want: "from",
		},
		{
			name: "subject before reply-to",
			message: {
				To:      {{Email: "person@example.com"}},
				Text:    "Hello.",
				Subject: "bad\r\nsubject",
				ReplyTo: invalid,
			},
			want: "subject",
		},
		{
			name: "reply-to before attachments",
			message: {
				To:          {{Email: "person@example.com"}},
				Text:        "Hello.",
				ReplyTo:     invalid,
				Attachments: {{}},
			},
			want: "reply-to",
		},
		{
			name: "attachments before the missing sender",
			message: {
				To:          {{Email: "person@example.com"}},
				Text:        "Hello.",
				Attachments: {{}},
			},
			want: "attachment",
		},
		{
			name: "missing sender last",
			message: {
				To:   {{Email: "person@example.com"}},
				Text: "Hello.",
			},
			want: "from address",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := test.message.Validate()

			if !errors.Is(err, mail.ErrInvalidMessage) || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Validate() = %v, want ErrInvalidMessage mentioning %q", err, test.want)
			}
		})
	}
}

// TestMessageZeroIsInvalid verifies neither validation nor submission treats a
// zero value as a declaration, even with mailer defaults.
func TestMessageZeroIsInvalid(t *testing.T) {
	t.Parallel()

	var message mail.Message

	if !errors.Is(message.Validate(), mail.ErrInvalidMessage) {
		t.Fatalf("Validate() = %v", message.Validate())
	}

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: {Email: "sender@example.com"},
	})

	if _, err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("Send() = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestMessageHTMLAndBCCOnly verifies neither a visible recipient nor a text
// fallback is required, and that a driver still needs a completed sender.
func TestMessageHTMLAndBCCOnly(t *testing.T) {
	t.Parallel()

	message := mail.Message{
		BCC:  {{Email: "hidden@example.com"}},
		HTML: "<p>Hello.</p>",
	}

	if err := mail.CheckSend(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("CheckSend() = %v, want missing completed sender", err)
	}

	message.From = mail.Address{Email: "sender@example.com"}

	if err := mail.CheckSend(t.Context(), message); err != nil {
		t.Fatalf("CheckSend() = %v", err)
	}
}

// TestCheckSendReportsCancellationFirst verifies a done context wins over a
// domain error, so callers can tell cancellation from a bad message.
func TestCheckSendReportsCancellationFirst(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if err := mail.CheckSend(ctx, mail.Message{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("CheckSend() = %v, want context.Canceled", err)
	}
}

// TestMessageCloneDetaches verifies Clone shares no storage with the original,
// including attachment bytes, and normalizes the empty disposition on the copy.
func TestMessageCloneDetaches(t *testing.T) {
	t.Parallel()

	message := mail.Message{
		From:        {Email: "sender@example.com"},
		To:          {{Email: "to@example.com"}},
		CC:          {{Email: "cc@example.com"}},
		BCC:         {{Email: "bcc@example.com"}},
		ReplyTo:     {{Email: "reply@example.com"}},
		Text:        "Hello.",
		Attachments: {{Filename: "report", ContentType: "text/plain", Data: []byte("data")}},
	}
	clone := message.Clone()

	message.To[0].Email = "changed@example.com"
	message.CC[0].Email = "changed@example.com"
	message.BCC[0].Email = "changed@example.com"
	message.ReplyTo[0].Email = "changed@example.com"
	message.Attachments[0].Filename = "changed"
	message.Attachments[0].Data[0] = 'X'

	got := []string{clone.To[0].Email, clone.CC[0].Email, clone.BCC[0].Email, clone.ReplyTo[0].Email}
	want := []string{"to@example.com", "cc@example.com", "bcc@example.com", "reply@example.com"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("addresses = %v, want %v", got, want)
	}

	if clone.Attachments[0].Filename != "report" || string(clone.Attachments[0].Data) != "data" {
		t.Fatalf("clone shares attachment storage: %#v", clone.Attachments[0])
	}

	if clone.Attachments[0].Disposition != mail.AttachmentDispositionAttachment {
		t.Fatalf("disposition = %q, want the attachment default", clone.Attachments[0].Disposition)
	}

	if message.Attachments[0].Disposition != "" {
		t.Fatal("Clone mutated the caller's attachment record")
	}
}

// TestMailerSendDetachesFromCaller verifies a driver or fake that retains the
// message is unaffected by the caller changing its slices afterwards.
func TestMailerSendDetachesFromCaller(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver)
	message := valid()
	message.Attachments = []mail.Attachment{{
		Filename:    "report",
		ContentType: "text/plain",
		Data:        []byte("data"),
	}}

	if _, err := mailer.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	message.To[0].Email = "changed@example.com"
	message.Attachments[0].Data[0] = 'X'

	driver.AssertSent(t, func(sent mail.Message) bool {
		return sent.To[0].Email == "person@example.com" && string(sent.Attachments[0].Data) == "data"
	})
}

// TestMailerSendValidatesBeforeDriver verifies an invalid message never reaches
// the driver, and that the failure keeps the portable sentinel.
func TestMailerSendValidatesBeforeDriver(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver)
	message := valid()
	message.To = []mail.Address{{Email: "invalid"}}

	if _, err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("Send() = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestMailerCompletesWithoutChangingMessage verifies sends do not modify the
// caller's value or overwrite its explicit reply destinations.
func TestMailerCompletesWithoutChangingMessage(t *testing.T) {
	t.Parallel()

	message := mail.Message{
		To:      {{Email: "person@example.com"}},
		Text:    "Hello.",
		ReplyTo: {{Email: "explicit@example.com"}},
	}
	driver := mailtest.New()
	mailer := mail.New(driver, {
		From:    {Email: "sender@example.com"},
		ReplyTo: {{Email: "default@example.com"}},
	})

	for range 2 {
		if _, err := mailer.Send(t.Context(), message); err != nil {
			t.Fatal(err)
		}
	}

	if message.From != (mail.Address{}) {
		t.Fatalf("original From = %v", message.From)
	}

	driver.AssertSent(t, func(sent mail.Message) bool {
		return sent.From.Email == "sender@example.com" && sent.ReplyTo[0].Email == "explicit@example.com"
	})
}

// TestMailerAppliesReplyToDefault verifies the default is copied onto a message
// without one, and that editing the delivered copy cannot change the mailer.
func TestMailerAppliesReplyToDefault(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From:    {Email: "sender@example.com"},
		ReplyTo: {{Email: "default@example.com"}},
	})
	message := mail.Message{
		To:   {{Email: "person@example.com"}},
		Text: "Hello.",
	}

	if _, err := mailer.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	sent := driver.Sent()
	sent[0].ReplyTo[0].Email = "changed@example.com"

	if got := mailer.Config().ReplyTo[0].Email; got != "default@example.com" {
		t.Fatalf("mailer default = %q", got)
	}

	if len(message.ReplyTo) != 0 {
		t.Fatal("Send modified the caller's reply-to list")
	}
}

// TestMailerRejectsInvalidReplyToDefault verifies message validation does not
// bypass an invalid address default supplied at the send boundary.
func TestMailerRejectsInvalidReplyToDefault(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From:    {Email: "sender@example.com"},
		ReplyTo: {{Email: "invalid"}},
	})
	message := mail.Message{
		To:   {{Email: "person@example.com"}},
		Text: "Hello.",
	}

	if _, err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("Send() = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestMailerPreservesExplicitSender verifies mailer defaults do not override an
// explicit sender.
func TestMailerPreservesExplicitSender(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: {Email: "default@example.com"},
	})
	message := valid()
	message.From = mail.Address{Email: "explicit@example.com"}

	if _, err := mailer.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	driver.AssertSent(t, func(sent mail.Message) bool {
		return sent.From.Email == "explicit@example.com"
	})
}

// TestMessageRejectsRecipientHeaderInjection verifies every recipient list
// validates display names before an injected header can reach a driver.
func TestMessageRejectsRecipientHeaderInjection(t *testing.T) {
	t.Parallel()

	address := mail.Address{Name: "Person\r\nBcc: attacker@example.com", Email: "person@example.com"}

	for _, message := range []mail.Message{
		{
			To:   {address},
			Text: "Hello.",
		},
		{
			CC:   {address},
			Text: "Hello.",
		},
		{
			BCC:  {address},
			Text: "Hello.",
		},
	} {
		message.From = mail.Address{Email: "sender@example.com"}

		if err := message.Validate(); !errors.Is(err, mail.ErrInvalidMessage) {
			t.Fatalf("Validate() = %v, want rejected recipient header", err)
		}
	}
}

// TestMessageRejectsAttachmentHeaderInjection verifies filename and MIME type
// line breaks fail validation instead of reaching MIME header writers.
func TestMessageRejectsAttachmentHeaderInjection(t *testing.T) {
	t.Parallel()

	for _, attachment := range []mail.Attachment{
		{
			Filename:    "report\r\nBcc: attacker@example.com",
			ContentType: "text/plain",
			Data:        []byte("data"),
		},
		{
			Filename:    "report",
			ContentType: "text/plain\r\nBcc: attacker@example.com",
			Data:        []byte("data"),
		},
	} {
		message := valid()
		message.Attachments = []mail.Attachment{attachment}

		if err := message.Validate(); !errors.Is(err, mail.ErrInvalidMessage) {
			t.Fatalf("Validate() = %v, want rejected attachment header", err)
		}
	}
}

// TestValidateDisclosesNoInput verifies diagnostics name the failing field but
// never include the address, subject or body values.
func TestValidateDisclosesNoInput(t *testing.T) {
	t.Parallel()

	message := valid()
	message.To = []mail.Address{{Email: "secret-mailbox"}}

	err := message.Validate()

	if err == nil || strings.Contains(err.Error(), "secret-mailbox") {
		t.Fatalf("Validate() = %v, want an error without the address", err)
	}
}

// TestAttachmentDispositionsJSONUsesStrings keeps attachment metadata portable
// across API and storage boundaries, including the unset default sentinel.
func TestAttachmentDispositionsJSONUsesStrings(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal([]mail.AttachmentDisposition{"", mail.AttachmentDispositionAttachment,
		mail.AttachmentDispositionInline})

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `["","attachment","inline"]` {
		t.Fatalf("dispositions JSON = %s", data)
	}
}
