package cloudflarecaptcha

import (
	"context"
	"errors"
	"net/http"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// rejectedProblem is the HTTP-only identity for visitor failures. Its safe
// presentation never includes extraction, provider or transport diagnostics.
var rejectedProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/cloudflare:cloudflarecaptcha:rejected",
	Title:  "Verification Rejected",
	Status: http.StatusForbidden,
	Detail: "Complete a new verification challenge before trying again.",
})

// unavailableProblem reports an uncertain provider result without encouraging
// automatic token replay. Applications can offer a fresh challenge later.
var unavailableProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/cloudflare:cloudflarecaptcha:unavailable",
	Title:  "Verification Unavailable",
	Status: http.StatusServiceUnavailable,
	Detail: "Verification is temporarily unavailable.",
})

// configurationProblem reports server configuration faults without disclosing
// credentials, hostname policies or native error text to the visitor.
var configurationProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/cloudflare:cloudflarecaptcha:configuration",
	Title:  "Verification Configuration Error",
	Status: http.StatusInternalServerError,
	Detail: "The server could not complete verification.",
})

// ExtractFunc obtains a sensitive token using application-owned request rules.
// Middleware does not provide a default extractor or inspect the body. Ordinary
// extraction errors mean ErrRejected. Errors wrapping context.Canceled or
// context.DeadlineExceeded mean ErrUnavailable, not visitor rejection. Errors
// wrapping ErrUnavailable or ErrConfiguration retain that classification;
// configuration takes precedence. Error strings are not rendered. Extractors
// shared by requests must be concurrency-safe.
//
// Example:
//
//	var extract cloudflarecaptcha.ExtractFunc = func(request *http.Request) (string, error) {
//		return request.Header.Get("X-Turnstile-Token"), nil
//	}
//	protect := cloudflarecaptcha.Middleware(verifier, extract)
//	_ = protect
type ExtractFunc = func(*http.Request) (string, error)

// MiddlewareOptions configures [Middleware]. When Middleware receives several
// literals, each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). It owns no request data.
//
// Example:
//
//	protect := cloudflarecaptcha.Middleware(verifier, extract, {
//		Action: "signup",
//	})
//	_ = protect
type MiddlewareOptions struct {
	// Action is the exact provider action required on every protected request.
	// Empty, the default, disables only the action comparison. Choose it from
	// server policy, not from request input.
	//
	// Example:
	//
	//	record := cloudflarecaptcha.MiddlewareOptions{
	//		Action: "login",
	//	}
	//	_ = record.Action
	Action string
}

// Middleware extracts once, verifies once, then invokes next only on success.
// It returns safe router problems: rejection 403, unavailable 503, configuration
// 500. Returned errors preserve classification and original causes for errors.Is
// and errors.As; their text and HTTP bodies omit sensitive diagnostics.
// Extraction cancellation or deadline errors skip verification and next, return
// unavailable 503, and do not add ErrRejected. ErrConfiguration takes precedence.
// No body sniffing, proxy header trust, remote-IP forwarding or evidence context
// storage is performed. Use Verify directly after decoding JSON once in a handler.
// Nil verifier, extractor or next handler is programmer misuse and panics. A
// zero verifier instead returns a configuration failure on requests. The
// [MiddlewareOptions] layers merge in order.
//
// Example:
//
//	turnstileToken := func(request *http.Request) (string, error) {
//		return request.Header.Get("X-Turnstile-Token"), nil
//	}
//
//	protect := cloudflarecaptcha.Middleware(verifier, turnstileToken, {
//		Action: "signup",
//	})
//	protected := protect(handler)
//	_ = protected
func Middleware(verifier *Verifier, extract ExtractFunc, layers ...MiddlewareOptions) router.Middleware {
	if verifier == nil || extract == nil {
		panic("cloudflarecaptcha: verifier and extractor required")
	}

	action := options.Merge(layers).Action

	return func(next router.Handler) router.Handler {
		if next == nil {
			panic("cloudflarecaptcha: next handler required")
		}

		return func(writer http.ResponseWriter, request *http.Request) error {
			token, err := extract(request)

			if err != nil {
				return httpFailure(err)
			}

			_, err = verifier.Verify(request.Context(), Input{Token: token, ExpectedAction: action})

			if err != nil {
				return httpFailure(err)
			}

			return next(writer, request)
		}
	}
}

// httpFailure wraps causes in safe text before attaching them to the immutable
// HTTP problem. Configuration takes precedence if a cause matches two classes.
func httpFailure(err error) error {
	class := ErrRejected
	details := rejectedProblem

	if errors.Is(err, ErrUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		class, details = ErrUnavailable, unavailableProblem
	}

	if errors.Is(err, ErrConfiguration) {
		class, details = ErrConfiguration, configurationProblem
	}

	return details.Derive({
		Cause: failure{class, err},
	})
}
