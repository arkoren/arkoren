package csrf_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"arkoren.dev/core/http/middleware/csrf"
)

// crossSitePost reports whether a cross-site POST from origin passes handler.
func crossSitePost(t *testing.T, handler func(http.ResponseWriter, *http.Request) error, origin string) bool {
	t.Helper()

	request := httptest.NewRequest(http.MethodPost, "https://service.example/", nil)
	request.Header.Set("Origin", origin)
	request.Header.Set("Sec-Fetch-Site", "cross-site")

	return handler(httptest.NewRecorder(), request) == nil
}

// TestLaterTrustedOriginsReplaceEarlier checks that the last non-empty list
// wins, so the earlier origin is no longer trusted.
func TestLaterTrustedOriginsReplaceEarlier(t *testing.T) {
	t.Parallel()

	handler := csrf.Middleware({
		TrustedOrigins: {
			"https://a.example",
		},
	}, {
		TrustedOrigins: {
			"https://b.example",
		},
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	if crossSitePost(t, handler, "https://a.example") {
		t.Fatal("replaced origin is still trusted")
	}

	if !crossSitePost(t, handler, "https://b.example") {
		t.Fatal("later origin is not trusted")
	}
}

// TestEmptyTrustedOriginsTrustNothing checks that omitted and empty lists add no
// cross-origin exception.
func TestEmptyTrustedOriginsTrustNothing(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]csrf.Options{
		nil,
		{
			{},
		},
		{
			{
				TrustedOrigins: []string{},
			},
		},
	} {
		handler := csrf.Middleware(layers...)(func(http.ResponseWriter, *http.Request) error {
			return nil
		})

		if crossSitePost(t, handler, "https://partner.example") {
			t.Fatalf("%v trusted a cross-site origin", layers)
		}
	}
}

// TestTrustedOriginsAreCopied checks that editing the caller's slice after
// construction cannot add or change a trusted origin.
func TestTrustedOriginsAreCopied(t *testing.T) {
	t.Parallel()

	origins := []string{"https://a.example"}
	handler := csrf.Middleware(csrf.Options{
		TrustedOrigins: origins,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	origins[0] = "https://evil.example"

	if crossSitePost(t, handler, "https://evil.example") {
		t.Fatal("caller edit changed the trusted origins")
	}

	if !crossSitePost(t, handler, "https://a.example") {
		t.Fatal("original origin lost")
	}
}
