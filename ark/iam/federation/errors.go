package federation

import (
	"errors"
	"net/http"

	"arkoren.dev/foundation/problem"

	"arkoren.dev/ark/iam/internal/storage"
)

// ErrNotMigrated is returned by [Links.Ping] when the table does not exist. Add
// [Links.Migrations] to the application's migrator and run them.
//
// Example:
//
//	if errors.Is(links.Ping(ctx), federation.ErrNotMigrated) {
//		// run the migrator
//	}
var ErrNotMigrated = storage.ErrNotMigrated

// ErrNotLinked is returned by [Links.Lookup], which never creates anything, for
// an external identity that belongs to no user, and by a login that lost the
// race to create one and then found no connection. A login that finds no user
// and may not create one is [ErrNoAccount]. It is a problem with status 401.
//
// Example:
//
//	_, err := links.Lookup(ctx, "https://accounts.google.com", "1089")
//	if errors.Is(err, federation.ErrNotLinked) {
//		// ask the user to log in and connect the provider
//	}
var ErrNotLinked = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:not-linked",
	Title:  "Account not linked",
	Detail: "No account is connected to this identity. Log in and connect the provider from your settings.",
	Status: http.StatusUnauthorized,
})

// ErrNoAccount is returned when a logged-out login presents a verified
// external identity that is connected to no user while [Options.SignUp] is off
// (the default), so no user is created. It is a problem with status 403: the
// provider verified the person, and the application refuses them an account;
// 401 would invite retrying with other credentials, and 404 would suggest a
// missing route. The detail tells the person to ask for an account or to log
// in another way and connect the provider. Nothing is stored, and the response
// is the same for every unknown identity.
//
// Example:
//
//	if errors.Is(err, federation.ErrNoAccount) {
//		// the application does not create accounts from provider logins
//	}
var ErrNoAccount = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:no-account",
	Title:  "No account for this identity",
	Detail: "No account is connected to this identity and sign-up with a provider is not open. Log in another way and connect the provider from your settings, or ask for an account.",
	Status: http.StatusForbidden,
})

// ErrEmailUnverified is returned when a logged-out login would create a user
// ([Options.SignUp]) but the provider did not prove an email for the identity
// ([auth.External.EmailVerified] false, or no email). It is a problem with
// status 403 and creates nothing. An account made from an unproven address
// would be an unverified one that the address's real owner could never tell
// apart from their own, and an identity without an email cannot be told to
// verify one. It does not apply to a login by an identity that is already
// connected, to a provider connected by a logged-in user, or to
// [Options.TakeOver], which has its own proof.
//
// Example:
//
//	if errors.Is(err, federation.ErrEmailUnverified) {
//		// ask the person to use a provider account with a verified email
//	}
var ErrEmailUnverified = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:email-unverified",
	Title:  "Provider email not verified",
	Detail: "The provider did not verify an email address for this identity, so no account can be created from it. Verify the email with the provider or sign in another way.",
	Status: http.StatusForbidden,
})

// ErrLinkedElsewhere is returned when an external identity is already connected
// to another user. It is a problem with status 409.
//
// Example:
//
//	if errors.Is(err, federation.ErrLinkedElsewhere) {
//		// the identity belongs to another account
//	}
var ErrLinkedElsewhere = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:linked-elsewhere",
	Title:  "Identity already connected",
	Detail: "This identity is already connected to another account.",
	Status: http.StatusConflict,
})

// ErrAlreadyLinked is returned when the user already has a different account
// connected from the same issuer: a user holds one connection per issuer. It is
// a problem with status 409.
//
// Example:
//
//	if errors.Is(err, federation.ErrAlreadyLinked) {
//		// disconnect the current one first
//	}
var ErrAlreadyLinked = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:already-linked",
	Title:  "Provider already connected",
	Detail: "Another account from this provider is already connected. Disconnect it first.",
	Status: http.StatusConflict,
})

// ErrLastLink is returned when disconnecting would leave the user no way to log
// in: it is their only connection and [Options.Fallback] reports no other
// method. It is a problem with status 409.
//
// Example:
//
//	if errors.Is(err, federation.ErrLastLink) {
//		// ask the user to set a password first
//	}
var ErrLastLink = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:last-link",
	Title:  "Last way to log in",
	Detail: "Set a password or connect another provider before disconnecting this one.",
	Status: http.StatusConflict,
})

// ErrNotFound is returned when a connection to remove does not exist or belongs
// to another user; the two look alike. It is a problem with status 404.
//
// Example:
//
//	if errors.Is(err, federation.ErrNotFound) {
//		// no such connection
//	}
var ErrNotFound = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:not-found",
	Title:  "Connection not found",
	Detail: "No such connection.",
	Status: http.StatusNotFound,
})

// ErrUnknownProvider is returned by the connect handler for a provider that is
// not mounted. It is a problem with status 404.
//
// Example:
//
//	if errors.Is(err, federation.ErrUnknownProvider) {
//		// no such provider
//	}
var ErrUnknownProvider = problem.New({
	Type:   "tag:arkoren.dev,2026-11:ark/access:federation:unknown-provider",
	Title:  "Unknown provider",
	Detail: "No such sign-in provider.",
	Status: http.StatusNotFound,
})

// ErrInvalidConfig is wrapped by the errors of [NewLinks] for an unusable
// configuration.
//
// Example:
//
//	_, err := federation.NewLinks(nil, nil)
//	fmt.Println(errors.Is(err, federation.ErrInvalidConfig)) // true
var ErrInvalidConfig = errors.New("federation: invalid configuration")
