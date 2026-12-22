package mail_test

import (
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/mail/mailtest"
)

// TestNewMessageRequiresRecipients verifies empty recipient lists are rejected
// before the body or optional settings, including on the zero published value.
func TestNewMessageRequiresRecipients(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{}, mail.Body{}, {
		Subject: "bad\r\nsubject",
	})

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) || !strings.Contains(message.Err().Error(), "recipient") {
		t.Fatalf("Err() = %v, want missing recipients", message.Err())
	}
}

// TestMessageZeroIsInvalid verifies neither inspection nor submission can treat
// an unconstructed value as a valid declaration, even with mailer defaults.
func TestMessageZeroIsInvalid(t *testing.T) {
	t.Parallel()

	var message mail.Message

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) {
		t.Fatalf("Err() = %v", message.Err())
	}

	if !errors.Is(message.Validate(), mail.ErrInvalidMessage) {
		t.Fatalf("Validate() = %v", message.Validate())
	}

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: mail.Address{Email: "sender@example.com"},
	})

	if _, err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("Send() = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestNewMessageRequiresBody verifies both empty representations are invalid
// and their positional error precedes any invalid optional setting.
func TestNewMessageRequiresBody(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{}, {
		From: mail.Address{Email: "invalid"},
	})

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) || !strings.Contains(message.Err().Error(), "body") {
		t.Fatalf("Err() = %v, want missing body", message.Err())
	}
}

// TestNewMessageHTMLAndBCCOnly verifies neither a visible recipient nor a text
// fallback is required, and that omitted From is valid until submission.
func TestNewMessageHTMLAndBCCOnly(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		BCC: []mail.Address{{
			Email: "hidden@example.com",
		}},
	}, mail.Body{HTML: "<p>Hello.</p>"})

	if err := message.Err(); err != nil {
		t.Fatal(err)
	}

	if message.HTMLBody() != "<p>Hello.</p>" || message.TextBody() != "" {
		t.Fatal("constructor changed body representations")
	}

	if err := mail.CheckSend(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("CheckSend() = %v, want missing completed sender", err)
	}
}

// TestNewMessageSnapshotsRecipients verifies construction owns the recipient
// lists, so later edits of the inputs change nothing.
func TestNewMessageSnapshotsRecipients(t *testing.T) {
	t.Parallel()

	recipients := mail.Recipients{
		To: []mail.Address{{
			Email: "to@example.com",
		}},
		CC: []mail.Address{{
			Email: "cc@example.com",
		}},
		BCC: []mail.Address{{
			Email: "bcc@example.com",
		}},
	}
	message := mail.NewMessage(recipients, mail.Body{Text: "Hello."})
	recipients.To[0].Email = "changed@example.com"
	recipients.CC[0].Email = "changed@example.com"
	recipients.BCC[0].Email = "changed@example.com"

	if message.To()[0].Email != "to@example.com" || message.CC()[0].Email != "cc@example.com" {
		t.Fatal("visible recipient inputs were retained")
	}

	if message.BCC()[0].Email != "bcc@example.com" {
		t.Fatal("hidden recipient input was retained")
	}
}

// TestNewMessageSnapshotsOptionalInputs verifies capture owns reply-to addresses,
// attachment metadata and bytes, even when inputs change afterwards.
func TestNewMessageSnapshotsOptionalInputs(t *testing.T) {
	t.Parallel()

	replies := []mail.Address{{
		Email: "reply@example.com",
	}}
	files := []mail.Attachment{{
		Filename:    "report",
		ContentType: "text/plain",
		Data:        []byte("data"),
	}}
	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		ReplyTo:     replies,
		Attachments: files,
	})
	replies[0].Email = "changed@example.com"
	files[0].Filename = "changed"
	files[0].Data[0] = 'X'

	if err := message.Err(); err != nil {
		t.Fatal(err)
	}

	if message.ReplyTo()[0].Email != "reply@example.com" || string(message.Attachments()[0].Data) != "data" {
		t.Fatal("optional inputs were retained")
	}
}

// TestNewMessageLaterLiteralReplacesFields verifies that later literals replace
// the fields they set, lists whole.
func TestNewMessageLaterLiteralReplacesFields(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		Subject: "first",
		ReplyTo: {
			{
				Email: "a@example.com",
			},
			{
				Email: "b@example.com",
			},
		},
	}, {
		Subject: "last",
		ReplyTo: {
			{
				Email: "c@example.com",
			},
		},
	})

	if message.Subject() != "last" || len(message.ReplyTo()) != 1 || message.ReplyTo()[0].Email != "c@example.com" {
		t.Fatalf("subject = %q, reply-to = %v", message.Subject(), message.ReplyTo())
	}
}

// TestMessageGettersDetachContainers verifies every list accessor, including
// attachment bytes, returns independent storage rather than mutable backdoors.
func TestMessageGettersDetachContainers(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "to@example.com",
		}},
		CC: []mail.Address{{
			Email: "cc@example.com",
		}},
		BCC: []mail.Address{{
			Email: "bcc@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From: mail.Address{Email: "sender@example.com"},
		ReplyTo: {
			mail.Address{Email: "reply@example.com"},
		},
		Attachments: {
			mail.Attachment{Filename: "report", ContentType: "text/plain", Data: []byte("data")},
		},
	})

	message.To()[0].Email = "changed@example.com"
	message.CC()[0].Email = "changed@example.com"
	message.BCC()[0].Email = "changed@example.com"
	message.ReplyTo()[0].Email = "changed@example.com"
	message.Attachments()[0].Filename = "changed"
	message.Attachments()[0].Data[0] = 'X'
	got := []string{message.To()[0].Email, message.CC()[0].Email, message.BCC()[0].Email, message.ReplyTo()[0].Email}
	want := []string{"to@example.com", "cc@example.com", "bcc@example.com", "reply@example.com"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("addresses = %v, want %v", got, want)
	}

	attachment := message.Attachments()[0]

	if attachment.Filename != "report" || string(attachment.Data) != "data" {
		t.Fatalf("getter changed attachment: %#v", attachment)
	}

	if err := message.Validate(); err != nil {
		t.Fatal(err)
	}
}

// TestMessageSubjectErrorKeepsFirstError verifies a rejected subject is
// reported ahead of a later invalid optional input.
func TestMessageSubjectErrorKeepsFirstError(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		Subject: "bad\r\nsubject",
		ReplyTo: {
			{
				Email: "invalid",
			},
		},
	})

	if !strings.Contains(message.Err().Error(), "subject") {
		t.Fatalf("Err() = %v", message.Err())
	}

	if !errors.Is(message.Validate(), message.Err()) {
		t.Fatal("submission discarded the construction error")
	}
}

// TestMessageFromIsValidated verifies an invalid explicit sender is an error,
// while an omitted sender is valid until the mailer completes it.
func TestMessageFromIsValidated(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From: mail.Address{Email: "invalid"},
	})

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) || !strings.Contains(message.Err().Error(), "from") {
		t.Fatalf("Err() = %v", message.Err())
	}
}

// TestMessageReplyToIsValidated verifies an invalid reply address is an error.
func TestMessageReplyToIsValidated(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		ReplyTo: {
			{
				Email: "invalid",
			},
		},
	})

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) || !strings.Contains(message.Err().Error(), "reply-to") {
		t.Fatalf("Err() = %v", message.Err())
	}
}

// TestMessageAttachmentIsValidated verifies a rejected attachment is an error.
func TestMessageAttachmentIsValidated(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		Attachments: {
			{},
		},
	})

	if !errors.Is(message.Err(), mail.ErrInvalidMessage) || !strings.Contains(message.Err().Error(), "attachment") {
		t.Fatalf("Err() = %v", message.Err())
	}
}

// TestMailerCompletesWithoutChangingMessage verifies repeated sends do not
// reconfigure the immutable message or overwrite its explicit reply destinations.
func TestMailerCompletesWithoutChangingMessage(t *testing.T) {
	t.Parallel()

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		ReplyTo: {
			{
				Email: "explicit@example.com",
			},
		},
	})

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: mail.Address{Email: "sender@example.com"},
		ReplyTo: {
			mail.Address{Email: "default@example.com"},
		},
	})

	for range 2 {
		if _, err := mailer.Send(t.Context(), message); err != nil {
			t.Fatal(err)
		}
	}

	if message.From() != (mail.Address{}) {
		t.Fatalf("original From = %v", message.From())
	}

	driver.AssertSent(t, func(sent mail.Message) bool {
		return sent.From().Email == "sender@example.com" && sent.ReplyTo()[0].Email == "explicit@example.com"
	})
}

// TestMailerRejectsInvalidReplyToDefault verifies declaration validation does
// not accidentally bypass invalid address defaults supplied at the send boundary.
func TestMailerRejectsInvalidReplyToDefault(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: mail.Address{Email: "sender@example.com"},
		ReplyTo: {
			mail.Address{Email: "invalid"},
		},
	})

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."})

	if _, err := mailer.Send(t.Context(), message); !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("Send() = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestMailerPreservesExplicitSender verifies repeated From calls replace the
// value and mailer defaults do not override an explicit completed sender.
func TestMailerPreservesExplicitSender(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver, {
		From: mail.Address{Email: "default@example.com"},
	})

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From: mail.Address{Email: "explicit@example.com"},
	})

	if _, err := mailer.Send(t.Context(), message); err != nil {
		t.Fatal(err)
	}

	driver.AssertSent(t, func(sent mail.Message) bool {
		return sent.From().Email == "explicit@example.com"
	})
}

// TestNewMessageRejectsRecipientHeaderInjection verifies every positional list
// validates address display names before an injected header can reach a driver.
func TestNewMessageRejectsRecipientHeaderInjection(t *testing.T) {
	t.Parallel()

	address := mail.Address{Name: "Person\r\nBcc: attacker@example.com", Email: "person@example.com"}

	for _, recipients := range []mail.Recipients{
		{
			To: []mail.Address{address},
		},
		{
			CC: []mail.Address{address},
		},
		{
			BCC: []mail.Address{address},
		},
	} {
		message := mail.NewMessage(recipients, mail.Body{Text: "Hello."})

		if !errors.Is(message.Err(), mail.ErrInvalidMessage) {
			t.Fatalf("Err() = %v, want rejected recipient header", message.Err())
		}
	}
}

// TestNewMessageRejectsAttachmentHeaderInjection verifies filename and MIME type
// line breaks fail construction instead of being passed to MIME header writers.
func TestNewMessageRejectsAttachmentHeaderInjection(t *testing.T) {
	t.Parallel()

	recipients := mail.Recipients{To: []mail.Address{{
		Email: "person@example.com",
	}}}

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
		message := mail.NewMessage(recipients, mail.Body{Text: "Hello."}, {
			Attachments: {
				attachment,
			},
		})

		if !errors.Is(message.Err(), mail.ErrInvalidMessage) {
			t.Fatalf("Err() = %v, want rejected attachment header", message.Err())
		}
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

// TestEmptyAttachmentDispositionDefaultsToAttachment preserves omitted regular
// attachment policy without changing the caller's original records.
func TestEmptyAttachmentDispositionDefaultsToAttachment(t *testing.T) {
	t.Parallel()

	attachments := []mail.Attachment{{
		Filename:    "report.txt",
		ContentType: "text/plain",
		Data:        []byte("report"),
	}}
	message := mail.NewMessage(mail.Recipients{To: []mail.Address{{
		Email: "reader@example.com",
	}}},
		mail.Body{Text: "Report attached."}, {
			Attachments: attachments,
		})

	if err := message.Err(); err != nil {
		t.Fatal(err)
	}

	if message.Attachments()[0].Disposition != mail.AttachmentDispositionAttachment {
		t.Fatalf("disposition = %q", message.Attachments()[0].Disposition)
	}

	if attachments[0].Disposition != "" {
		t.Fatal("default normalization mutated caller attachment")
	}
}
