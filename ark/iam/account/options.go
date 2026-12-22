package account

import (
	"errors"
	"net/url"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/http/link"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/mail"
	"arkoren.dev/core/service/queue"

	"arkoren.dev/ark/iam/internal/storage"
)

// Options configures [NewDirectory]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]); a field
// cannot be reset to its zero value by a later literal. The directory keeps its
// own copy of the values: the bus, the dispatcher and the verification are
// shared, not copied.
//
// Example:
//
//	directory, err := account.NewDirectory(db, store, clientIP, {
//		Instance: "tenant_a",
//		Events:   events,
//	})
type Options struct {
	// Instance selects a named instance: tables are prefixed "<instance>_" and
	// the migration group gains ":<instance>", so two directories can share one
	// database. The name is 1 to 20 bytes of [a-z0-9_] starting with a letter.
	// Two instances without distinct names collide when their migrations are
	// added. The default, empty, is the default instance.
	Instance string

	// Events publishes [UserCreated], [EmailVerified] and [UserDeleted], and the
	// core [auth.UserForgotten] event of the provider. The default, nil,
	// publishes nothing.
	Events *event.Bus

	// Queue is the dispatcher that stores the module's background work.
	// Verification needs it: a registration and the resend route store one job
	// each on it and return, and the worker that runs [Directory.RegisterJobs]
	// sends the email. Through the facade, iam.Options.Queue sets it for every
	// package, so only code that builds a [Directory] by itself sets it. The
	// jobs run on the queue "iam"; see [Directory.RegisterJobs]. The default,
	// nil, is valid only without Verification.
	Queue *queue.Dispatcher

	// Verification turns email verification on: it makes
	// [Directory.VerifyHandler] and [Directory.ResendHandler] work, and
	// [Directory.SendVerification] and [Directory.RegisterJobs] exist for the
	// worker. The default, nil, leaves verification off. A value that
	// [NewVerification] did not build makes [NewDirectory] fail with
	// [ErrInvalidConfig].
	Verification *Verification
}

// Verification is the email verification of a [Directory]: the signer that
// authenticates the links, the mailer that sends them and the application page
// they open. Build it with [NewVerification] and give it to
// [Options.Verification]. The zero value is invalid.
//
// A verification link is a value that signer signs and that stops working by
// itself; the package keeps no verification table and runs no goroutine:
//
//   - It is bound to the user's current email and verified flag ([link.NewBinding]),
//     so changing the email, or verifying it by any means (a completed password
//     reset, say), invalidates every link sent before, and it expires after
//     [VerificationOptions.TTL].
//   - A registration of a new address and each resend store one job on the
//     [Options.Queue] dispatcher and return. A failing dispatch on a resend
//     answers 500; on registration it is logged and the answer stays 202.
//   - The stored job later reaches [Directory.SendVerification] in a worker,
//     which signs the link and sends the email through the mailer. Its error is
//     returned so the queue retries, which means one request may send more than
//     once.
//
// Use a signer whose key is reserved for links; a verification link is
// authenticated for its path, so the links of other features never verify here.
//
// Example:
//
//	var verification = account.NewVerification(signer, mailer, "https://app.example.com/verify-email")
type Verification struct {
	// signer authenticates the links.
	signer *link.Signer

	// mailer sends the emails.
	mailer *mail.Mailer

	// url is the application page the links open.
	url string

	// options is the completed optional part.
	options VerificationOptions
}

// VerificationOptions configures [NewVerification]. Every field is optional.
// When several literals are passed, a later non-zero field replaces the
// earlier one.
//
// Example:
//
//	verification := account.NewVerification(signer, mailer, verifyURL, {
//		TTL: 48 * time.Hour,
//	})
type VerificationOptions struct {
	// Email replaces the default verification email, a short plain-text message
	// that shows the link and when it expires. It runs in the worker for every
	// send, once per attempt, and must not keep the message: its Signed value is
	// a credential. The default, nil, is the built-in email.
	Email VerifyEmailFunc

	// TTL is how long a verification link is valid. The default, zero, is
	// [DefaultVerifyTTL]. A negative value makes [NewDirectory] fail with
	// [ErrInvalidConfig].
	TTL time.Duration
}

// NewVerification returns the email verification for [Options.Verification].
// signer, mailer and the page address are required: [NewDirectory] fails with
// [ErrInvalidConfig] when any is nil or invalid, or when [Options.Queue] is
// missing. page is the application page that the link opens, for example
// "https://app.example.com/verify-email". The signed value travels in the URL
// fragment ([VerifyMessage.Link]), so the page reads it from location.hash and
// posts it to POST /email/verify. It must be an absolute URL without a
// fragment. Nothing is validated or sent here, and the arguments are shared,
// not copied.
//
// Example:
//
//	verification := account.NewVerification(signer, mailer, "https://app.example.com/verify-email", {
//		Email: verifyEmail,
//	})
func NewVerification(signer *link.Signer, mailer *mail.Mailer, page string, layers ...VerificationOptions) *Verification {
	return &Verification{
		signer:  signer,
		mailer:  mailer,
		url:     page,
		options: options.Merge(layers),
	}
}

// validate checks the settings no field can check alone. job is the
// verification job of the instance, whose own validation is part of it.
func (settings Options) validate(job queue.Job[VerifyRequest]) error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if settings.Verification == nil {
		return nil
	}
	if err := settings.Verification.validate(settings.Queue); err != nil {
		return err
	}

	return job.Err()
}

// validate checks what a verification needs to send its emails: a non-negative
// link lifetime, a signer, a mailer, the dispatcher that stores the job, and the
// page as an absolute URL without a fragment, because the signed value is
// appended as the fragment.
func (verification *Verification) validate(dispatcher *queue.Dispatcher) error {
	if verification.options.TTL < 0 {
		return errors.New("negative verification lifetime")
	}
	if verification.signer == nil || verification.mailer == nil || dispatcher == nil {
		return errors.New("Verification needs a signer, a mailer and a queue dispatcher (Options.Queue, or Options.Queue of the iam facade); build it with NewVerification")
	}
	if page, err := url.Parse(verification.url); err != nil || !page.IsAbs() || page.Host == "" || page.Fragment != "" {
		return errors.New("Verification needs the verification page as an absolute URL without a fragment")
	}

	return nil
}

// VerifyEmailFunc writes the email of an email verification: message describes
// the request and href is the page link to put in the body, the application's
// verification URL with the signed value in its fragment. The result needs the
// recipient message.Address and a body; the sender comes from the mailer's
// defaults unless the message sets it. A message that fails validation is a
// permanent failure of the job, because retrying cannot fix it.
//
// Example:
//
//	var verifyEmail account.VerifyEmailFunc = func(message account.VerifyMessage, href string) mail.Message {
//		return mail.NewMessage({
//			To: {
//				{
//					Email: message.Address,
//				},
//			},
//		}, {
//			Text: href,
//		}, {
//			Subject: "Confirm your email address",
//		})
//	}
type VerifyEmailFunc = func(message VerifyMessage, href string) mail.Message
