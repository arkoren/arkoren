package session_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/http/session"
	"arkoren.dev/core/service/cache"
	"arkoren.dev/core/service/cache/memorycache"
)

// issuedCookie runs a request that writes to the session and returns the one
// cookie the middleware sets.
func issuedCookie(t *testing.T, layers ...session.Options) *http.Cookie {
	t.Helper()

	store := cache.New(memorycache.New())
	handler := session.Middleware(store, layers...)(router.Handler(func(_ http.ResponseWriter, request *http.Request) error {
		return mustSession(request).Put(session.NewField[int]("user_id"), 42)
	}))

	response := router.Handler(handler).Record(httptest.NewRequest(http.MethodGet, "/", nil))

	if len(response.Cookies()) != 1 {
		t.Fatalf("cookies = %v, want one", response.Cookies())
	}

	return response.Cookies()[0]
}

// TestCookieDefaultsAreSecure pins every default cookie attribute: Secure,
// HttpOnly, SameSite=Lax, Path=/, host-only, unpartitioned, host-prefixed name.
func TestCookieDefaultsAreSecure(t *testing.T) {
	t.Parallel()

	cookie := issuedCookie(t)

	if cookie.Name != "__Host-arkoren.session" || !cookie.Secure || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" ||
		cookie.Partitioned {
		t.Fatalf("cookie = %#v", cookie)
	}
}

// TestCookieAppliesOptions verifies each cookie option reaches the cookie, that
// HttpOnly cannot be turned off and that Secure follows AllowInsecure only.
func TestCookieAppliesOptions(t *testing.T) {
	t.Parallel()

	cookie := issuedCookie(t, {
		Name:        "sid",
		Path:        "/app",
		Domain:      "example.com",
		SameSite:    "strict",
		Partitioned: true,
	})

	if cookie.Name != "sid" || cookie.Path != "/app" || cookie.Domain != "example.com" ||
		cookie.SameSite != http.SameSiteStrictMode || !cookie.Partitioned || !cookie.Secure || !cookie.HttpOnly {
		t.Fatalf("cookie = %#v", cookie)
	}

	cookie = issuedCookie(t, {
		AllowInsecure: true,
	})

	if cookie.Secure || !cookie.HttpOnly || cookie.Name != "arkoren.session" {
		t.Fatalf("insecure cookie = %#v", cookie)
	}
}
