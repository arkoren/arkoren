package cors

import (
	"net/http"
	"slices"
	"time"

	"arkoren.dev/core/options"
)

// defaultMaxAge is the preflight cache lifetime when [Options.MaxAge] is zero.
const defaultMaxAge = 5 * time.Minute

// Options configures [Middleware]. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]), except
// for the four lists, which are described below. Each field maps to a CORS
// response header.
//
// Example:
//
//	r := router.New()
//	r.Use(cors.Middleware({
//		AllowedOrigins: {
//			"https://app.example.com",
//		},
//		AllowCredentials: true,
//	}))
type Options struct {
	// AllowedOrigins is the list of origins permitted to make cross-origin
	// requests. "*" allows any origin without credentials; combining it with
	// AllowCredentials panics when the middleware is built. Other entries must
	// be bare ASCII origins with a scheme, hostname, and optional port in
	// [0, 65535]. Userinfo, paths, query/fragment delimiters, and wildcard host
	// patterns panic. Hosts and schemes are lowercased; international hosts
	// must use ASCII punycode.
	//
	// A nil list, the default, allows any origin ("*"). A non-nil empty list
	// grants no origin: it is the stricter reading and, unlike other options,
	// the last layer that sets the list wins even when it is empty, so a later
	// empty list also clears an earlier one.
	AllowedOrigins []string

	// AllowedMethods is the list of HTTP methods allowed in cross-origin
	// requests, returned in Access-Control-Allow-Methods for preflight
	// requests. A nil list, the default, is GET, POST and HEAD; a non-nil empty
	// list allows none and, like AllowedOrigins, the last layer that sets the
	// list wins.
	AllowedMethods []string

	// AllowedHeaders is the list of request headers allowed in cross-origin
	// requests, returned in Access-Control-Allow-Headers for preflight
	// requests. A nil list, the default, is Accept and Content-Type; a non-nil
	// empty list allows none and, like AllowedOrigins, the last layer that sets
	// the list wins.
	AllowedHeaders []string

	// ExposedHeaders is the list of response headers that browsers may read,
	// returned in Access-Control-Expose-Headers. The default, none, exposes
	// nothing beyond the safelisted headers.
	ExposedHeaders []string

	// AllowCredentials allows requests with credentials such as cookies, HTTP
	// authentication, or client TLS certificates. The default is false. It must
	// not be combined with the wildcard origin, which includes omitting
	// AllowedOrigins: the middleware panics when it is built.
	AllowCredentials bool

	// MaxAge is how long browsers may cache preflight results, rounded down to
	// whole seconds. The default, zero, is 5 minutes. Exactly -1 omits the
	// Access-Control-Max-Age header; any other negative value keeps the
	// default.
	MaxAge time.Duration
}

// complete merges layers and applies the defaults. It returns lists that the
// middleware owns. The four allow lists follow their own rule so that an
// explicitly empty list stays distinct from an omitted one: the last layer with
// a non-nil list wins, and only a list that no layer set receives its default.
func complete(layers []Options) Options {
	settings := options.Merge(layers)

	for _, layer := range layers {
		if layer.AllowedOrigins != nil {
			settings.AllowedOrigins = slices.Clone(layer.AllowedOrigins)
		}

		if layer.AllowedMethods != nil {
			settings.AllowedMethods = slices.Clone(layer.AllowedMethods)
		}

		if layer.AllowedHeaders != nil {
			settings.AllowedHeaders = slices.Clone(layer.AllowedHeaders)
		}
	}

	if settings.AllowedOrigins == nil {
		settings.AllowedOrigins = []string{"*"}
	}

	if settings.AllowedMethods == nil {
		settings.AllowedMethods = []string{http.MethodGet, http.MethodPost, http.MethodHead}
	}

	if settings.AllowedHeaders == nil {
		settings.AllowedHeaders = []string{"Accept", "Content-Type"}
	}

	if settings.MaxAge == 0 || settings.MaxAge < -1 {
		settings.MaxAge = defaultMaxAge
	}

	return settings
}
