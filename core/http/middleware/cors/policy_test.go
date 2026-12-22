package cors_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"arkoren.dev/core/http/middleware/cors"
	"arkoren.dev/core/http/router"
)

// requireOriginPanic checks construction rejection through the public API,
// without depending on the private origin parser or a particular panic string.
func requireOriginPanic(t *testing.T, origin string) {
	t.Helper()

	defer func() {
		if recover() == nil {
			t.Errorf("configured origin %q was accepted", origin)
		}
	}()
	cors.Middleware({
		AllowedOrigins: {
			origin,
		},
	})
}

// TestCORSRejectsNonOriginURLs covers URL components and host patterns that
// cannot appear in the middleware's documented bare, serialized origins.
func TestCORSRejectsNonOriginURLs(t *testing.T) {
	t.Parallel()

	for _, origin := range []string{
		"https://user:password@app.example",
		"https://app.example#fragment",
		"https://app.example#",
		"https://app.example?",
		"https://*.example",
		"https://:443",
		"https://[not-ipv6]",
		"https://app.example:65536",
		"https://app.example:",
	} {
		requireOriginPanic(t, origin)
	}
}

// TestCORSCredentialsFollowMergedOrigins checks validation of the merged
// literals: a later literal may replace an intermediate wildcard before
// credentials apply.
func TestCORSCredentialsFollowMergedOrigins(t *testing.T) {
	t.Parallel()

	handler := cors.Middleware({
		AllowCredentials: true,
	}, {
		AllowedOrigins: {
			"https://app.example",
		},
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://app.example")

	response := router.Handler(handler).Record(request)

	requireHeader(t, response, "Access-Control-Allow-Credentials", "true")
}

// TestCORSRejectsWildcardCredentials confirms that a wildcard in any allow-list
// position cannot authorize credentialed browser requests.
func TestCORSRejectsWildcardCredentials(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("expected credential policy rejection")
		}
	}()
	cors.Middleware({
		AllowedOrigins: {
			"https://app.example",
			"*",
		},
	}, {
		AllowCredentials: true,
	})
}

// TestCORSCredentialsWithOmittedOriginsPanic confirms that omitting the origin
// list (the wildcard default) cannot be combined with credentials.
func TestCORSCredentialsWithOmittedOriginsPanic(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("credentials with the default wildcard were accepted")
		}
	}()
	cors.Middleware({
		AllowCredentials: true,
	})
}

// TestCORSZeroAndOtherNegativeMaxAgeKeepDefault checks that only exactly -1
// omits the cache header: zero and any other negative value send 300 seconds.
func TestCORSZeroAndOtherNegativeMaxAgeKeepDefault(t *testing.T) {
	t.Parallel()

	for _, maxAge := range []time.Duration{0, -2, -time.Hour} {
		handler := cors.Middleware({
			MaxAge: maxAge,
		})(func(http.ResponseWriter, *http.Request) error {
			return nil
		})

		request := httptest.NewRequest(http.MethodOptions, "/", nil)
		request.Header.Set("Origin", "https://app.example")
		request.Header.Set("Access-Control-Request-Method", http.MethodPost)

		requireHeader(t, router.Handler(handler).Record(request), "Access-Control-Max-Age", "300")
	}
}

// TestCORSMaxAgeRoundsDownWithoutFloatLoss checks a valid long duration just
// below a whole second, where float conversion can round the header upward.
func TestCORSMaxAgeRoundsDownWithoutFloatLoss(t *testing.T) {
	t.Parallel()

	handler := cors.Middleware({
		MaxAge: (1<<30)*time.Second - time.Nanosecond,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodOptions, "/", nil)
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodGet)

	response := router.Handler(handler).Record(request)

	requireHeader(t, response, "Access-Control-Max-Age", "1073741823")
}

// TestCORSExplicitEmptyOriginsStayClosed prevents security validation from
// turning an intentional nonnil empty list back into the permissive default.
func TestCORSExplicitEmptyOriginsStayClosed(t *testing.T) {
	t.Parallel()

	handler := cors.Middleware({
		AllowedOrigins:   {},
		AllowCredentials: true,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://app.example")

	response := router.Handler(handler).Record(request)

	requireHeader(t, response, "Access-Control-Allow-Origin", "")
	requireHeader(t, response, "Access-Control-Allow-Credentials", "")
}

// TestCORSExplicitEmptyPreflightListsStayEmpty preserves independent method,
// header, and cache-header omissions without resetting them to defaults.
func TestCORSExplicitEmptyPreflightListsStayEmpty(t *testing.T) {
	t.Parallel()

	handler := cors.Middleware({
		AllowedMethods: {},
		AllowedHeaders: {},
		MaxAge:         -1,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodOptions, "/", nil)
	request.Header.Set("Origin", "https://app.example")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)

	response := router.Handler(handler).Record(request)

	requireHeader(t, response, "Access-Control-Allow-Origin", "*")
	requireHeader(t, response, "Access-Control-Allow-Methods", "")
	requireHeader(t, response, "Access-Control-Allow-Headers", "")
	requireHeader(t, response, "Access-Control-Max-Age", "")
}

// TestCORSLaterNilOriginListCannotReopen keeps nil distinct from a nonnil empty
// list: a later omitted list never reopens an earlier explicit empty one.
func TestCORSLaterNilOriginListCannotReopen(t *testing.T) {
	t.Parallel()

	handler := cors.Middleware({
		AllowedOrigins: {},
	}, {
		AllowedOrigins: nil,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Origin", "https://app.example")

	response := router.Handler(handler).Record(request)

	requireHeader(t, response, "Access-Control-Allow-Origin", "")
}
