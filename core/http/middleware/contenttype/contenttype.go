package contenttype

import (
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// suffixPrefix marks an allowed-list entry that matches a structured syntax
// suffix, such as "+json" for application/problem+json.
const suffixPrefix = "+"

// ErrUnsupportedMediaType is the default error returned for a request whose
// Content-Type is missing or not allowed.
//
// Example:
//
//	failure := contenttype.ErrUnsupportedMediaType.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrUnsupportedMediaType = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/middleware/contenttype:unsupported-media-type",
	Title:  "Unsupported Media Type",
	Detail: "The request Content-Type is not supported by this endpoint.",
	Status: http.StatusUnsupportedMediaType,
})

// unsafeMethods are the methods that change state and are checked even when
// the request has no body.
var unsafeMethods = []string{
	http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, "QUERY",
}

// typedWriteMethods are the unsafe methods that must declare an allowed
// Content-Type even when the request has no body, because they normally carry
// a representation. DELETE and QUERY are exempt: a bodyless request is their
// ordinary form.
var typedWriteMethods = []string{
	http.MethodPost, http.MethodPut, http.MethodPatch,
}

// complete returns a copy of settings with the defaults applied: the allowed
// list is a lowercase, trimmed, owned slice (application/json and "+json" when
// empty), and only a completely zero problem becomes [ErrUnsupportedMediaType].
// Missing members in a nonzero problem remain the HTTP renderer's
// responsibility.
func complete(settings Options) Options {
	allowed := settings.Allowed

	if len(allowed) == 0 {
		allowed = []string{"application/json", suffixPrefix + "json"}
	}

	settings.Allowed = make([]string, len(allowed))

	for i, entry := range allowed {
		settings.Allowed[i] = strings.ToLower(strings.TrimSpace(entry))
	}

	if reflect.ValueOf(settings.ErrorResponse).IsZero() {
		settings.ErrorResponse = ErrUnsupportedMediaType
	}

	return settings
}

// Middleware rejects requests whose Content-Type is not allowed. The default
// response is 415 Unsupported Media Type as RFC 9457 problem details;
// [Options.ErrorResponse] can replace it. With [Options.Events], every rejection
// publishes [Rejected], independently of the configured response status.
//
// A request carrying a body must have an allowed media type; a missing or
// malformed Content-Type is rejected. A request without a body is judged by its
// method:
//
//   - Safe methods (GET, HEAD, OPTIONS and the like) always pass.
//   - POST, PUT and PATCH must send an allowed Content-Type even without a
//     body. A missing one is rejected, so an empty cross-site form post cannot
//     slip through by omitting or faking the header.
//   - DELETE and QUERY pass without a Content-Type, but a Content-Type they do
//     send must be allowed.
//
// Clients that send a bodyless POST, PUT or PATCH must now set a Content-Type
// such as application/json; earlier versions let that request through.
//
//	r.Use(contenttype.Middleware())
//	r.Use(contenttype.Middleware({
//		Allowed: {
//			"application/json",
//			"application/x-www-form-urlencoded",
//		},
//	}))
func Middleware(layers ...Options) router.Middleware {
	config := complete(options.Merge(layers))

	return func(next router.Handler) router.Handler {
		return func(writer http.ResponseWriter, request *http.Request) error {
			if !acceptable(request, config.Allowed) {
				// Report any parsed base type, even when media parameters are invalid.
				mediaType, _, _ := mime.ParseMediaType(request.Header.Get("Content-Type"))

				config.Events.Emit(request.Context(), Rejected, RejectedEvent{
					Method:    request.Method,
					Path:      request.URL.Path,
					MediaType: mediaType,
				})

				return config.ErrorResponse
			}

			return next(writer, request)
		}
	}
}

// acceptable reports whether request satisfies the allowed media types. A
// bodyless request is exempt only when its method is safe, or when it is a
// DELETE or QUERY with no Content-Type; see [Middleware].
func acceptable(request *http.Request, allowed []string) bool {
	contentType := request.Header.Get("Content-Type")

	if request.ContentLength == 0 {
		if !slices.Contains(unsafeMethods, request.Method) {
			return true
		}

		if contentType == "" && !slices.Contains(typedWriteMethods, request.Method) {
			return true
		}
	}

	return allows(allowed, contentType)
}

// allows reports whether the Content-Type header value is one of allowed.
func allows(allowed []string, contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)

	if err != nil {
		return false
	}

	return slices.ContainsFunc(allowed, func(entry string) bool {
		suffix, found := strings.CutPrefix(entry, suffixPrefix)

		if found {
			return strings.HasSuffix(mediaType, suffixPrefix+suffix)
		}

		return mediaType == entry
	})
}
