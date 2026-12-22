package oauthauth

import (
	"errors"
	"net/http"

	"arkoren.dev/foundation/problem"
)

// ErrInvalidLoginRequest is returned when a login request contains an unsafe
// or malformed local redirect target.
//
// Example:
//
//	if errors.Is(err, oauth.ErrInvalidLoginRequest) {
//		// The return_to value was rejected.
//	}
var ErrInvalidLoginRequest = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/oauth:oauthauth:invalid-login-request",
	Title:  "Invalid login request",
	Detail: "The login request could not be processed.",
	Status: http.StatusBadRequest,
})

// ErrInvalidCallback is returned when a callback cannot be verified: the
// login cookie is missing, expired or tampered with, an ID-token check fails,
// the provider reports an error, or the code exchange returns invalid_grant
// (including a consumed code). [Client.NativeHandler] returns it for a native
// ID token that fails verification or whose nonce is missing, spent, expired or
// different from the one issued to the session. Cookie deletion is not a server-side replay cache.
// Returned errors preserve causes; LoginFailed payloads contain only this
// template when classified as an invalid callback, not those causes.
//
// Example:
//
//	if errors.Is(err, oauth.ErrInvalidCallback) {
//		// Ask the user to start the login again.
//	}
var ErrInvalidCallback = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/oauth:oauthauth:invalid-callback",
	Title:  "Invalid authentication callback",
	Detail: "The authentication callback could not be verified.",
	Status: http.StatusBadRequest,
})

// ErrProviderUnavailable is returned when the provider cannot complete an
// authentication operation.
//
// Example:
//
//	if errors.Is(err, oauth.ErrProviderUnavailable) {
//		// Retry later.
//	}
var ErrProviderUnavailable = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/oauth:oauthauth:provider-unavailable",
	Title:  "Authentication provider unavailable",
	Detail: "The authentication provider could not complete the request.",
	Status: http.StatusBadGateway,
})

// ErrNotStarted is returned when the client is used before [Client.Start]
// has discovered the OIDC provider.
//
// Example:
//
//	if errors.Is(err, oauth.ErrNotStarted) {
//		// Start has not succeeded yet.
//	}
var ErrNotStarted = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/oauth:oauthauth:not-started",
	Title:  "Authentication not ready",
	Detail: "The authentication client has not started.",
	Status: http.StatusServiceUnavailable,
})

// ErrUnsupported is returned when an operation needs OIDC but the provider is
// plain OAuth2, such as [Client.Verify].
//
// Example:
//
//	if errors.Is(err, oauth.ErrUnsupported) {
//		// Use an OIDC provider for bearer tokens.
//	}
var ErrUnsupported = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/oauth:oauthauth:unsupported",
	Title:  "Operation not supported",
	Detail: "The authentication provider does not support this operation.",
	Status: http.StatusNotImplemented,
})

// ErrNoAudiences is returned by [Client.Verify] when the client has no
// accepted audiences. Configure them with [Options.Audiences]: the client ID is
// deliberately not a default, because it is the audience of ID tokens.
//
// Example:
//
//	if errors.Is(err, oauth.ErrNoAudiences) {
//		// Set Options.Audiences to "https://api.example.com" in the client options.
//	}
var ErrNoAudiences = errors.New("oauth: Verify requires Options.Audiences")

// ErrNoNativeAudiences is returned by [Client.NativeHandler] when the client
// has no accepted native audiences. Configure them with
// [Options.NativeAudiences]: neither the client ID nor an API audience is
// a default, because a native ID token is issued to the mobile app's own client.
//
// Example:
//
//	if errors.Is(err, oauth.ErrNoNativeAudiences) {
//		// Set Options.NativeAudiences to "com.example.app" in the client options.
//	}
var ErrNoNativeAudiences = errors.New("oauth: native login requires Options.NativeAudiences")

// ErrNoChallengeURL is returned by [Client.CallbackHandler] when the login requires a
// second factor but [Options.ChallengeURL] is unset. The pending login is
// ended first; the callback never completes a login without its second factor.
//
// Example:
//
//	if errors.Is(err, oauth.ErrNoChallengeURL) {
//		// Set Options.ChallengeURL to "/login/challenge" in the client options.
//	}
var ErrNoChallengeURL = errors.New("oauth: second factor required but Options.ChallengeURL is unset")

// invalidCallback adds callback failure details to the standard problem. A nil
// err adds only the reason.
func invalidCallback(err error) problem.Details {
	return ErrInvalidCallback.Derive({
		Extensions: {
			"reason": "invalid_callback",
		},
		Cause: err,
	})
}

// invalidLoginRequest adds login-request failure details to the standard problem.
func invalidLoginRequest(err error) problem.Details {
	return ErrInvalidLoginRequest.Derive({
		Extensions: {
			"reason": "invalid_login_request",
		},
		Cause: err,
	})
}

// providerUnavailable adds the provider error to the standard problem.
func providerUnavailable(err error) problem.Details {
	return ErrProviderUnavailable.Derive({
		Cause: err,
	})
}
