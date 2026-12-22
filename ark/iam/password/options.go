package password

import (
	"context"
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

// Options configures [NewVerifier]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]); a field
// cannot be reset to its zero value by a later literal, and a hook of a later
// literal replaces the earlier hook. The verifier keeps its own copy of the
// values: the bus, the dispatcher, the reset and the hooks are shared, not
// copied.
//
// Example:
//
//	verifier, err := password.NewVerifier(provider, db, store, clientIP, hasher, users, {
//		Queue: dispatcher,
//		Reset: password.NewReset(signer, mailer, "https://app.example.com/reset-password", {
//			TTL: 30 * time.Minute,
//		}),
//	})
type Options struct {
	// Instance selects a named instance: tables are prefixed "<instance>_" and
	// the migration group gains ":<instance>". The name is 1 to 20 bytes of
	// [a-z0-9_] starting with a letter. The default, empty, is the default
	// instance.
	Instance string

	// Events publishes [Changed] and [WasReset]. The default, nil, publishes
	// nothing.
	Events *event.Bus

	// Queue is the dispatcher that stores the module's background work. Reset
	// needs it: the forgot-password route stores one job per request on it and
	// returns, and the worker that runs [Verifier.RegisterJobs] sends the
	// email. Through the facade, iam.Options.Queue sets it for every package,
	// so only code that builds a [Verifier] by itself sets it. The jobs run on
	// the queue "iam"; see [Verifier.RegisterJobs]. The default, nil, is valid
	// only without Reset.
	Queue *queue.Dispatcher

	// Registration enables self-service registration: [Verifier.RegisterHandler]
	// creates users with [Users.Create] and the facade mounts POST /register. The
	// default, false, leaves it off, because most applications add users
	// themselves (an invite, an admin, a social sign-up) and an open
	// registration route is an abuse surface they never asked for. With false
	// the handler panics at composition. [NewVerifier] ignores true, with one
	// warning, when [Users.Create] is nil: nothing could create the user.
	// Through the facade with the built-in users, registration also needs
	// Reset: iam.New ignores it, with a warning, without it, because the reset
	// notice is how the owner of an address that someone else registered first
	// learns of it and recovers the account.
	Registration bool

	// Reset turns forgotten-password recovery on: it makes
	// [Verifier.ForgotHandler] and [Verifier.ResetHandler] work, and
	// [Verifier.SendReset] and [Verifier.RegisterJobs] exist for the worker. The
	// default, nil, leaves recovery off. A value that [NewReset] did not build
	// makes [NewVerifier] fail with [ErrInvalidConfig].
	Reset *Reset

	// Policy replaces the password policy, which by default requires
	// [MinLength] to [MaxLength] bytes. It returns an error wrapping
	// [ErrInvalidPassword] to reject a password; any other error is an
	// infrastructure failure. The default, nil, is the built-in policy.
	Policy func(ctx context.Context, password string) error

	// Registered runs after [Verifier.RegisterHandler] committed a new user, for
	// work that must follow a registration such as sending an email
	// verification. The handler never logs the user in; it answers 202 and the
	// user logs in afterwards. An error is logged and does not fail the
	// request: the user is registered either way, and a mail outage must not
	// turn into a failed signup. Through the facade, the verification the
	// facade requests runs first and this hook after it. The default, nil, runs
	// nothing.
	Registered func(ctx context.Context, subject, identifier string) error

	// Taken runs when [Verifier.RegisterHandler] meets an identifier that
	// already belongs to a user, with the identifier as typed. It is where the
	// owner is told that someone tried to register: dispatch the same kind of
	// work as Registered does for a new user, so the two paths cost the same
	// and the answer, 202 for both, reveals nothing. [Verifier.RequestReset]
	// with [ResetRequest.Notice] set is the reset notice. An error is logged
	// and does not change the answer. Through the facade, the owner notice of
	// the facade runs first and this hook after it. The default, nil, runs
	// nothing.
	Taken func(ctx context.Context, identifier string) error

	// AfterChange runs in [Verifier.ChangeHandler] after the new password is
	// stored and before the caller's other logins end, for what must not
	// survive a password change, such as the user's device tokens. An error
	// fails the request; the password has changed by then, so the client may
	// retry. Through the facade, the token revocation of the facade runs first
	// and this hook after it, and both run even when one fails: their errors
	// are joined. The default, nil, runs nothing.
	AfterChange func(ctx context.Context, subject string) error
}

// Reset is the forgotten-password recovery of a [Verifier]: the signer that
// authenticates the links, the mailer that sends them and the application page
// they open. Build it with [NewReset] and give it to [Options.Reset]. The zero
// value is invalid.
//
// The package keeps no reset table and runs no goroutine; a reset link is a
// value that the signer signs and that stops working by itself:
//
//   - It is bound to the user's current stored password hash
//     ([link.NewBinding]), so the first successful reset or password change
//     invalidates every link sent before, and it expires after
//     [ResetOptions.TTL].
//   - The forgot-password route stores one job on the [Options.Queue] dispatcher
//     per request (and the notice to the owner of a taken identifier, with
//     [ResetRequest.Notice] set, see [Options.Taken]) and returns, or returns an
//     error, which answers 500 so the client retries. The job carries the
//     identifier exactly as typed and is stored whether or not the user exists,
//     so the response and its timing reveal nothing.
//   - The stored job later reaches [Verifier.SendReset] in a worker, which looks
//     the user up, signs the link and sends the email through the mailer. Its
//     error is returned so the queue retries, which means one request may send
//     more than once.
//
// Use a signer whose key is reserved for links, and share it only with code that
// signs distinct paths; a reset link is authenticated for its path, so links of
// other features never work here.
//
// Example:
//
//	var reset = password.NewReset(signer, mailer, "https://app.example.com/reset-password")
type Reset struct {
	// signer authenticates the links.
	signer *link.Signer

	// mailer sends the emails.
	mailer *mail.Mailer

	// url is the application page the links open.
	url string

	// options is the completed optional part.
	options ResetOptions
}

// ResetOptions configures [NewReset]. Every field is optional. When several
// literals are passed, a later non-zero field replaces the earlier one.
//
// Example:
//
//	reset := password.NewReset(signer, mailer, resetURL, {
//		TTL: 30 * time.Minute,
//	})
type ResetOptions struct {
	// Email replaces the default reset email, a short plain-text message that
	// says who asked, shows the link and when it expires. It runs in the worker
	// for every send, once per attempt, and must not keep the message: its
	// Signed value is a credential. Notice emails (see [ResetMessage.Notice])
	// go through the same function, so a custom email must handle both
	// wordings. The default, nil, is the built-in email.
	Email ResetEmailFunc

	// TTL is how long a reset link is valid. The default, zero, is
	// [DefaultResetTTL]. A negative value makes [NewVerifier] fail with
	// [ErrInvalidConfig].
	TTL time.Duration
}

// NewReset returns the forgotten-password recovery for [Options.Reset]. signer,
// mailer and the page address are required: [NewVerifier] fails with
// [ErrInvalidConfig] when any is nil or invalid, or when [Options.Queue] is
// missing. page is the page of the application that the link opens, for
// example "https://app.example.com/reset-password". The signed value travels
// in the URL fragment ([ResetMessage.Link]), so the page reads it from
// location.hash and posts it to POST /password/reset. It must be an absolute
// URL without a fragment. Nothing is validated or sent here, and the arguments
// are shared, not copied.
//
// Example:
//
//	reset := password.NewReset(signer, mailer, "https://app.example.com/reset-password", {
//		Email: resetEmail,
//	})
func NewReset(signer *link.Signer, mailer *mail.Mailer, page string, layers ...ResetOptions) *Reset {
	return &Reset{
		signer:  signer,
		mailer:  mailer,
		url:     page,
		options: options.Merge(layers),
	}
}

// ResetEmailFunc writes the email of a password reset: message describes the
// request and href is the page link to put in the body, the application's reset
// URL with the signed value in its fragment. The result needs the recipient
// message.Address and a body; the sender comes from the mailer's defaults unless
// the message sets it. A message that fails validation is a permanent failure of
// the job, because retrying cannot fix it.
//
// Example:
//
//	var resetEmail password.ResetEmailFunc = func(message password.ResetMessage, href string) mail.Message {
//		return mail.NewMessage({
//			To: {
//				{
//					Email: message.Address,
//				},
//			},
//		}, {
//			Text: href,
//		}, {
//			Subject: "Reset your password",
//		})
//	}
type ResetEmailFunc = func(message ResetMessage, href string) mail.Message

// validate checks the settings no field can check alone. job is the reset job
// of the instance, whose own validation is part of it.
func (settings Options) validate(job queue.Job[ResetRequest]) error {
	if err := storage.ValidInstance(settings.Instance); err != nil {
		return err
	}
	if settings.Reset == nil {
		return nil
	}
	if err := settings.Reset.validate(settings.Queue); err != nil {
		return err
	}

	return job.Err()
}

// validate checks what a reset needs to send its emails: a non-negative link
// lifetime, a signer, a mailer, the dispatcher that stores the job, and the page
// as an absolute URL without a fragment, because the signed value is appended as
// the fragment.
func (reset *Reset) validate(dispatcher *queue.Dispatcher) error {
	if reset.options.TTL < 0 {
		return errors.New("negative reset lifetime")
	}
	if reset.signer == nil || reset.mailer == nil || dispatcher == nil {
		return errors.New("Reset needs a signer, a mailer and a queue dispatcher (Options.Queue, or Options.Queue of the iam facade); build it with NewReset")
	}
	if page, err := url.Parse(reset.url); err != nil || !page.IsAbs() || page.Host == "" || page.Fragment != "" {
		return errors.New("Reset needs the reset page as an absolute URL without a fragment")
	}

	return nil
}
