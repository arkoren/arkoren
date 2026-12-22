// Package slogmail provides a development [mail.Driver] that logs each message to
// a [log/slog.Logger] instead of sending it.
//
// The driver logs sender, recipients, subject, and body sizes at the
// configured level. Attachment bytes are never logged. Use [DetailBody] to
// include message bodies.
//
// # Example
//
//	import "arkoren.dev/core/service/mail"
//
//	driver := slogmail.New({
//		Logger: logger,
//		Detail: slogmail.DetailBody,
//	})
//	mailer := mail.New(driver, {
//		From: mail.Address{Email: "noreply@example.com"},
//	})
//	_, err := mailer.Send(ctx, message)
//	if err != nil {
//		return err
//	}
//
// New takes optional [Options] literals for Logger, Level and Detail; later
// literals replace earlier fields. Nil Logger resolves slog.Default when
// sending. Construction logs and sends nothing.
package slogmail
