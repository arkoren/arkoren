package slogmail_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/mail/mailtest"
	"arkoren.dev/core/service/mail/slogmail"
)

// TestConformance verifies the driver passes the mail conformance suite.
func TestConformance(t *testing.T) {
	mailtest.Run(t, func(*testing.T) mail.Driver {
		return slogmail.New({
			Logger: slog.New(slog.DiscardHandler),
		})
	})
}

// TestSendLogsMessageWithoutAttachmentData verifies the log output.
func TestSendLogsMessageWithoutAttachmentData(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	driver := slogmail.New({
		Logger: logger,
	}, {
		Detail: slogmail.DetailBody,
	})

	message := mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "b@example.com",
		}},
	}, mail.Body{Text: "body-text"}, {
		From:    mail.Address{Email: "a@example.com"},
		Subject: "Welcome",
		Attachments: {
			mail.Attachment{
				Filename:    "f.txt",
				ContentType: "text/plain",
				Data:        []byte("secret-bytes"),
			},
		},
	})

	receipt, err := driver.Send(t.Context(), message)

	if err != nil {
		t.Fatal(err)
	}

	logged := output.String()

	for _, want := range []string{"Welcome", "body-text", "b@example.com", "f.txt", receipt.ID} {
		if !strings.Contains(logged, want) {
			t.Errorf("log %q does not contain %q", logged, want)
		}
	}

	if strings.Contains(logged, "secret-bytes") {
		t.Errorf("log contains attachment bytes: %q", logged)
	}
}

// TestSendOmitsBodyByDefault verifies summary detail hides bodies.
func TestSendOmitsBodyByDefault(t *testing.T) {
	var output bytes.Buffer
	driver := slogmail.New({
		Logger: slog.New(slog.NewTextHandler(&output, nil)),
	})

	_, err := driver.Send(t.Context(), mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "b@example.com",
		}},
	}, mail.Body{Text: "body-text"}, {
		From: mail.Address{Email: "a@example.com"},
	}))

	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(output.String(), "body-text") {
		t.Errorf("log contains body: %q", output.String())
	}
}

// Example logs a message instead of sending it.
func Example() {
	handler := slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey || attr.Key == "id" {
				return slog.Attr{}
			}

			return attr
		},
	})

	driver := slogmail.New({
		Logger: slog.New(handler),
	})

	_, err := driver.Send(context.Background(), mail.NewMessage(mail.Recipients{
		To: []mail.Address{{
			Email: "person@example.com",
		}},
	}, mail.Body{Text: "Hello."}, {
		From:    mail.Address{Email: "noreply@example.com"},
		Subject: "Welcome",
	}))
	fmt.Println(err)
	// Output:
	// level=INFO msg="mail message" from=<noreply@example.com> to=<person@example.com> cc="" bcc="" reply_to="" subject=Welcome text_bytes=6 html_bytes=0 attachments=""
	// <nil>
}
