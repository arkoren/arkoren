package cors

import (
	"net/http"
	"slices"

	"arkoren.dev/core/http/router"
)

// policy holds the CORS response values computed once from a config.
type policy struct {
	// origins is the normalized allow list.
	origins []string

	// anyOrigin reports whether responses use the "*" origin.
	anyOrigin bool

	// credentials reports whether credentials are allowed.
	credentials bool

	// methods, headers, exposed, and maxAge are the joined header values;
	// empty values are omitted.
	methods, headers, exposed, maxAge string
}

// Middleware creates a Cross-Origin Resource Sharing middleware from the
// merged [Options] literals. It sets CORS headers for allowed origins and
// answers their preflight OPTIONS requests with 204 No Content. Other requests
// continue to the next handler without CORS permission headers.
//
// It panics when an allowed origin is not "*" or a bare
// ASCII origin such as "https://example.com", or when credentials are combined
// with "*". Origins cannot contain userinfo, a path, query/fragment delimiters,
// wildcard host patterns, or a port outside [0, 65535].
//
// Without literals it allows common JSON API usage without credentials. Nil
// lists receive defaults; explicit empty lists remain empty ([Options]).
//
// Example:
//
//	routes.Use(cors.Middleware({
//		AllowedOrigins: {
//			"https://app.example.com",
//		},
//		AllowCredentials: true,
//	}))
func Middleware(layers ...Options) router.Middleware {
	policy := newPolicy(complete(layers))

	return func(next router.Handler) router.Handler {
		return func(writer http.ResponseWriter, request *http.Request) error {
			return policy.handle(writer, request, next)
		}
	}
}

// handle applies precomputed browser permissions to one request. Disallowed
// origins still reach next without CORS headers; CORS is not authorization.
// Recognized allowed preflights commit 204 here. Other requests preserve next's
// response and return its error unchanged.
func (policy policy) handle(writer http.ResponseWriter, request *http.Request, next router.Handler) error {
	header := writer.Header()

	// Responses differ by Origin unless every origin gets "*", so caches must
	// key on it even for requests without an Origin header.
	if !policy.anyOrigin {
		header.Add("Vary", "Origin")
	}

	origin := request.Header.Get("Origin")

	if origin == "" || !policy.allows(origin) {
		return next(writer, request)
	}

	policy.setOrigin(header, origin)

	// preflight distinguishes browser CORS negotiation from ordinary OPTIONS.
	// Only recognized preflights finish here without calling the next handler.
	preflight := request.Method == http.MethodOptions && request.Header.Get("Access-Control-Request-Method") != ""

	if !preflight {
		setHeader(header, "Access-Control-Expose-Headers", policy.exposed)

		return next(writer, request)
	}

	header.Add("Vary", "Access-Control-Request-Method")
	header.Add("Vary", "Access-Control-Request-Headers")
	setHeader(header, "Access-Control-Allow-Methods", policy.methods)
	setHeader(header, "Access-Control-Allow-Headers", policy.headers)
	setHeader(header, "Access-Control-Max-Age", policy.maxAge)
	writer.WriteHeader(http.StatusNoContent)

	return nil
}

// allows reports whether origin is on the allow list.
func (policy policy) allows(origin string) bool {
	return slices.ContainsFunc(policy.origins, func(candidate string) bool {
		return candidate == "*" || candidate == origin
	})
}

// setOrigin writes the allowed origin and credentials headers.
func (policy policy) setOrigin(header http.Header, origin string) {
	if policy.anyOrigin {
		header.Set("Access-Control-Allow-Origin", "*")
	} else {
		header.Set("Access-Control-Allow-Origin", origin)
	}

	if policy.credentials {
		header.Set("Access-Control-Allow-Credentials", "true")
	}
}

// setHeader writes value unless it is empty.
func setHeader(header http.Header, name, value string) {
	if value != "" {
		header.Set(name, value)
	}
}
