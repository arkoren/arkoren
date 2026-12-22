package mail_test

import (
	"context"
	"errors"
	"testing"

	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/mail/mailtest"
)

// TestMailReplyToCopiesInput verifies input ownership and publication
// independently of Config's returned-slice copy.
func TestMailReplyToCopiesInput(t *testing.T) {
	t.Parallel()

	addresses := []mail.Address{{
		Email: "support@example.com",
	}}
	mailer := mail.New(mailtest.New(), {
		ReplyTo: addresses,
	})
	addresses[0].Email = "input-edited@example.com"

	config := mailer.Config()

	if len(config.ReplyTo) != 1 || config.ReplyTo[0].Email != "support@example.com" {
		t.Fatalf("ReplyTo = %#v", config.ReplyTo)
	}

	config.ReplyTo[0].Email = "snapshot-edited@example.com"

	if mailer.Config().ReplyTo[0].Email != "support@example.com" {
		t.Fatal("returned snapshot changed retained defaults")
	}
}

// TestMailReplyToLaterListReplacesEarlier verifies that a later literal's list
// replaces an earlier one whole and that an empty list does not clear it.
func TestMailReplyToLaterListReplacesEarlier(t *testing.T) {
	t.Parallel()

	mailer := mail.New(nil, {
		ReplyTo: {
			{
				Email: "first@example.com",
			},
			{
				Email: "second@example.com",
			},
		},
	}, {
		ReplyTo: {
			{
				Email: "support@example.com",
			},
		},
	}, {
		ReplyTo: {},
	})

	if replyTo := mailer.Config().ReplyTo; len(replyTo) != 1 || replyTo[0].Email != "support@example.com" {
		t.Fatalf("ReplyTo = %#v", replyTo)
	}
}

// TestAddressStringQuotesDisplayName verifies Address uses RFC 5322 quoting.
func TestAddressStringQuotesDisplayName(t *testing.T) {
	t.Parallel()

	address := mail.Address{
		Name:  `Doe, "Jane"`,
		Email: "jane@example.com",
	}

	if value := address.String(); value != `"Doe, \"Jane\"" <jane@example.com>` {
		t.Fatalf("address = %q", value)
	}
}

// TestMailerSendAppliesDefaults verifies send applies configured message defaults.
func TestMailerSendAppliesDefaults(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver,
		{
			From: mail.Address{Email: "noreply@example.com"},
		},
		{
			ReplyTo: {
				mail.Address{Email: "help@example.com"},
			},
		},
	)

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."})

	receipt, err := mailer.Send(context.Background(), message)

	if err != nil {
		t.Fatal(err)
	}

	if receipt.ID != "fake-1" {
		t.Fatalf("receipt = %#v", receipt)
	}

	sent := driver.Sent()[0]

	if sent.From().Email != "noreply@example.com" {
		t.Fatalf("from = %#v", sent.From())
	}

	if len(sent.ReplyTo()) != 1 || sent.ReplyTo()[0].Email != "help@example.com" {
		t.Fatalf("reply-to = %#v", sent.ReplyTo())
	}

	if message.From() != (mail.Address{}) || len(message.ReplyTo()) != 0 {
		t.Fatal("default completion changed the original message")
	}
}

// TestMailerConfigReturnsCopy verifies defaults cannot mutate mailer state.
func TestMailerConfigReturnsCopy(t *testing.T) {
	t.Parallel()

	replyTo := mail.Address{Email: "help@example.com"}
	mailer := mail.New(mailtest.New(), {
		ReplyTo: {
			replyTo,
		},
	})

	config := mailer.Config()
	config.ReplyTo[0].Email = "changed@example.com"

	if mailer.Config().ReplyTo[0].Email != "help@example.com" {
		t.Fatalf("config = %#v", mailer.Config())
	}
}

// TestMailerSendRejectsInvalidMessageBeforeDriver verifies validation precedes dispatch.
func TestMailerSendRejectsInvalidMessageBeforeDriver(t *testing.T) {
	t.Parallel()

	driver := mailtest.New()
	mailer := mail.New(driver)

	_, err := mailer.Send(context.Background(), mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From:    mail.Address{Email: "sender@example.com"},
		Subject: "bad\r\nBcc: attacker@example.com",
	}))

	if !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("error = %v", err)
	}

	driver.AssertNothingSent(t)
}

// TestMessageValidateAcceptsInlineAttachment verifies valid inline attachments are accepted.
func TestMessageValidateAcceptsInlineAttachment(t *testing.T) {
	t.Parallel()

	err := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{HTML: `<img src="cid:logo">`}, {
		From: mail.Address{Email: "sender@example.com"},
		Attachments: {
			mail.Attachment{
				Filename:    "logo.png",
				ContentType: "image/png",
				Data:        []byte("image"),
				Disposition: mail.AttachmentDispositionInline,
				ContentID:   "logo",
			},
		},
	}).Validate()

	if err != nil {
		t.Fatal(err)
	}
}

// TestMessageValidateRejectsRegularAttachmentContentID verifies regular attachments reject content IDs.
func TestMessageValidateRejectsRegularAttachmentContentID(t *testing.T) {
	t.Parallel()

	err := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From: mail.Address{Email: "sender@example.com"},
		Attachments: {
			mail.Attachment{
				Filename:    "report.pdf",
				ContentType: "application/pdf",
				Data:        []byte("report"),
				ContentID:   "report",
			},
		},
	}).Validate()

	if !errors.Is(err, mail.ErrInvalidMessage) {
		t.Fatalf("error = %v", err)
	}
}
