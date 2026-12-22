package slogmail

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"strings"

	"arkoren.dev/core/options"
	"arkoren.dev/core/service/mail"
)

// Detail selects how much of a message the [Driver] logs.
// Empty input selects DetailSummary. Other unknown values also omit bodies;
// only DetailBody enables logging potentially sensitive message text.
//
//	Example: _ = slogmail.New({
//		Detail: slogmail.DetailSummary,
//	})
type Detail string

const (
	// DetailSummary logs addresses, subject, body sizes, and attachment
	// metadata.
	//
	// Example: _ = slogmail.New({
	//	Detail: slogmail.DetailSummary,
	// })
	DetailSummary Detail = "summary"

	// DetailBody additionally logs the text and HTML bodies.
	// Use it only when logging message contents is acceptable.
	//
	// Example: _ = slogmail.New({
	//	Detail: slogmail.DetailBody,
	// })
	DetailBody Detail = "body"
)

// Options configures [New]. Every field is optional and its zero value is the
// default. When [New] receives several literals, each non-zero field of a later
// one replaces the earlier value (see [options.Merge]).
//
// Example:
//
//	driver := slogmail.New({
//		Detail: slogmail.DetailBody,
//	})
//	_ = driver
type Options struct {
	// Logger selects the shared destination for one record per accepted
	// message. Nil resolves [slog.Default] when Send runs, including later
	// default changes.
	Logger *slog.Logger

	// Level is the severity of each message record. Zero is [slog.LevelInfo];
	// logger filtering still controls whether the record is written.
	Level slog.Level

	// Detail selects summary-only logging or [DetailBody], which additionally
	// logs text and HTML bodies. Empty selects [DetailSummary]. Attachment
	// contents are never logged; enable body logging only when its disclosure is
	// acceptable.
	Detail Detail
}

// Driver implements [mail.Driver] by logging messages instead of sending them.
// It is meant for local development: even the default summary logs addresses,
// including BCC, and the subject. Construct it with New; it owns no lifecycle.
// Its receipt records this simulated acceptance, not external submission.
//
// Example:
//
//	driver := slogmail.New({
//		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
//	})
//	mailer := mail.New(driver)
//	_ = mailer.Driver()
type Driver struct {
	// config holds the merged options with defaults applied.
	config Options
}

var _ mail.Driver = (*Driver)(nil)

// New creates a logging [Driver] from optional literals; later literals
// replace earlier fields as [options.Merge] describes. The logger remains shared.
//
// Example:
//
//	driver := slogmail.New({
//		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
//		Detail: slogmail.DetailBody,
//	})
//	_ = driver
func New(layers ...Options) *Driver {
	settings := options.Merge(layers)
	settings.Detail = cmp.Or(settings.Detail, DetailSummary)

	return &Driver{config: settings}
}

// Send checks message with [mail.CheckSend], logs it, and returns a receipt with a generated
// message ID. It returns the context error when ctx is done and an error
// wrapping [mail.ErrInvalidMessage] when message is invalid. Nothing from
// message is retained and attachment bytes are never logged.
// The context must be nonnil. Nil Logger resolves slog.Default per call;
// logger filtering can suppress the record without failing this simulated send.
// Message-ID generation errors return a zero receipt with the original cause.
//
// Example:
//
//	driver := slogmail.New({
//		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
//	})
//	receipt, err := driver.Send(ctx, message) // message includes From.
//	if err != nil {
//		return err
//	}
//	_ = receipt.ID
func (driver *Driver) Send(ctx context.Context, message mail.Message) (mail.Receipt, error) {
	if err := mail.CheckSend(ctx, message); err != nil {
		return mail.Receipt{}, err
	}

	messageID, err := mail.NewMessageID("slog.invalid")

	if err != nil {
		return mail.Receipt{}, fmt.Errorf("generate message id: %w", err)
	}

	logger := driver.config.Logger

	if logger == nil {
		logger = slog.Default()
	}

	logger.LogAttrs(ctx, driver.config.Level, "mail message", driver.attrs(message, messageID)...)

	return mail.Receipt{ID: messageID}, nil
}

// attrs describes message as log attributes, without attachment data.
func (driver *Driver) attrs(message mail.Message, messageID string) []slog.Attr {
	attrs := []slog.Attr{
		slog.String("id", messageID),
		slog.String("from", message.From().String()),
		slog.String("to", formatAll(message.To())),
		slog.String("cc", formatAll(message.CC())),
		slog.String("bcc", formatAll(message.BCC())),
		slog.String("reply_to", formatAll(message.ReplyTo())),
		slog.String("subject", message.Subject()),
		slog.Int("text_bytes", len(message.TextBody())),
		slog.Int("html_bytes", len(message.HTMLBody())),
		slog.String("attachments", describeAttachments(message.Attachments())),
	}

	if driver.config.Detail == DetailBody {
		attrs = append(attrs,
			slog.String("text", message.TextBody()),
			slog.String("html", message.HTMLBody()),
		)
	}

	return attrs
}

// formatAll renders addresses as comma-separated RFC 5322 mailboxes.
func formatAll(addresses []mail.Address) string {
	values := make([]string, 0, len(addresses))

	for _, address := range addresses {
		values = append(values, address.String())
	}

	return strings.Join(values, ", ")
}

// describeAttachments summarizes attachments by name, type, and size.
func describeAttachments(attachments []mail.Attachment) string {
	values := make([]string, 0, len(attachments))

	for _, attachment := range attachments {
		values = append(values, fmt.Sprintf("%s (%s, %d bytes)", attachment.Filename, attachment.ContentType, len(attachment.Data)))
	}

	return strings.Join(values, ", ")
}
