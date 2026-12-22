package gcpcaptcha

import (
	"context"
	"errors"
	"net/http"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// ExtractFunc reads the application-selected token location exactly once.
// Ordinary errors reject the request. ErrUnavailable, context.Canceled and
// context.DeadlineExceeded produce unavailable responses; ErrConfiguration takes
// precedence over all other categories. Original causes remain inspectable but
// their text is hidden. Shared extractors must be concurrency-safe. Middleware
// does not parse forms, inspect JSON or buffer request bodies.
//
// Example:
//
//	var extract gcpcaptcha.ExtractFunc = func(request *http.Request) (string, error) {
//		return request.Header.Get("X-Captcha-Token"), nil
//	}
type ExtractFunc = func(*http.Request) (string, error)

// MiddlewareOptions configures [Middleware]. The minimum score is not here: it
// has no safe default, so it is a required argument. When Middleware receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]).
//
// Example:
//
//	protect := gcpcaptcha.Middleware(verifier, extract, 0.7, {
//		Action: "login",
//	})
type MiddlewareOptions struct {
	// Action is the expected browser interaction, sent to Google and verified
	// locally. Empty, the default, skips the action check; that is only for
	// integrations that intentionally use no actions (for example checkbox keys
	// rendered explicitly). Universal keys require a nonempty action.
	//
	// Example:
	//
	//	record := gcpcaptcha.MiddlewareOptions{
	//		Action: "login",
	//	}
	//	_ = record.Action
	Action string
}

// rejectedProblem is the safe public denial response; causes stay internal.
var rejectedProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/gcp:gcpcaptcha:rejected",
	Title:  "CAPTCHA rejected",
	Status: http.StatusForbidden,
})

// unavailableProblem exposes no provider or transport diagnostic data.
var unavailableProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/gcp:gcpcaptcha:unavailable",
	Title:  "CAPTCHA unavailable",
	Status: http.StatusServiceUnavailable,
})

// configurationProblem fails closed when route policy or credentials are invalid.
var configurationProblem = problem.New({
	Type:   "tag:arkoren.dev,2026-09:driver/gcp:gcpcaptcha:configuration",
	Title:  "CAPTCHA configuration error",
	Status: http.StatusInternalServerError,
})

// Middleware extracts a token, verifies it once and admits only scores of at
// least minScore. It never falls back to another location or fails open.
// minScore is required and has no default: it must be finite and within [0,1],
// inclusive. Zero is valid but still requires token authenticity, origin and a
// present risk-analysis message; omitted or null proto3 score scalars count as
// zero, just like an explicit 0. An invalid threshold, nil verifier or nil
// extractor produces a handler returning a safe 500 without extraction or
// verification. The [MiddlewareOptions] layers merge in order.
// Ordinary extraction and authenticity denials return safe 403 problems;
// unavailable/cancellation/deadline failures return 503 and configuration failures
// return 500, retaining errors.Is causes. Configuration takes precedence over
// unavailable, which takes precedence over rejection. Extraction operational
// failures do not acquire a spurious ErrRejected identity.
// No IP or user-agent signal is inferred; use Verify for explicit signals or
// richer risk policy. The original body reaches the next handler unchanged
// unless the application's own extractor consumes it.
//
// Example:
//
//	protect := gcpcaptcha.Middleware(verifier, func(request *http.Request) (string, error) {
//		return request.Header.Get("X-Captcha-Token"), nil
//	}, 0.7, {
//		Action: "login",
//	})
//	routes.Use(protect)
func Middleware(verifier *Verifier, extract ExtractFunc, minScore float64, layers ...MiddlewareOptions) router.Middleware {
	settings := options.Merge(layers)
	configurationErr := middlewareConfiguration(verifier, extract, minScore)

	return func(next router.Handler) router.Handler {
		return func(writer http.ResponseWriter, request *http.Request) error {
			if configurationErr != nil {
				return httpError(configurationErr)
			}

			if err := verifyRequest(request, verifier, extract, minScore, settings.Action); err != nil {
				return httpError(err)
			}

			return next(writer, request)
		}
	}
}

// middlewareConfiguration checks required objects separately from score policy.
func middlewareConfiguration(verifier *Verifier, extract ExtractFunc, minScore float64) error {
	if verifier == nil || extract == nil || !validScore(minScore) {
		return ErrConfiguration
	}

	return nil
}

// verifyRequest applies the application's extraction and score policy in order.
func verifyRequest(request *http.Request, verifier *Verifier, extract ExtractFunc, minScore float64, action string) error {
	token, err := extract(request)

	if err != nil {
		return err
	}

	assessment, err := verifier.Verify(request.Context(), Input{Token: token, ExpectedAction: action})

	if err != nil {
		return err
	}

	if assessment.Score < minScore {
		return ErrRejected
	}

	return nil
}

// httpError classifies extraction and verification errors at the HTTP boundary.
// Configuration wins over unavailable/cancellation, which wins over rejection.
// The safe wrapper adds only the selected class and retains original causes.
func httpError(err error) error {
	class, details := ErrRejected, rejectedProblem

	if errors.Is(err, ErrUnavailable) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		class, details = ErrUnavailable, unavailableProblem
	}

	if errors.Is(err, ErrConfiguration) {
		class, details = ErrConfiguration, configurationProblem
	}

	return details.Derive({
		Cause: safeError(class, err),
	})
}
