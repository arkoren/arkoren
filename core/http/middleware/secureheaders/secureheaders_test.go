package secureheaders_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"arkoren.dev/core/http/middleware/secureheaders"
	"arkoren.dev/core/http/router"
)

// ExampleOptions demonstrates that disabling one header leaves the other
// recommended defaults in place and does not opt into persistent HSTS.
func ExampleOptions() {
	routes := router.New()
	routes.Use(secureheaders.Middleware({
		DisableFrameOptions: true,
	}))

	recorder := httptest.NewRecorder()

	routes.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "https://service.example/", nil))
	fmt.Printf("%q %q %q\n", recorder.Header().Get("X-Frame-Options"),
		recorder.Header().Get("Strict-Transport-Security"), recorder.Header().Get("X-Content-Type-Options"))
	// Output: "" "" "nosniff"
}

// TestDisabledHeadersAreOmittedAndDefaultsRemain checks every Disable field
// omits exactly its header and wins over a value in the same or a later literal.
func TestDisabledHeadersAreOmittedAndDefaultsRemain(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		DisableFrameOptions:          true,
		DisableContentSecurityPolicy: true,
		FrameOptions:                 "SAMEORIGIN",
	}, {
		ContentSecurityPolicy: "default-src 'self'",
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest("GET", "/", nil))

	if response.Header.Get("X-Frame-Options") != "" || response.Header.Get("Content-Security-Policy") != "" {
		t.Fatal("disabled header was set")
	}

	if response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("recommended defaults were lost")
	}
}

// TestDisableFieldsOmitEveryRecommendedHeader checks each Disable field.
func TestDisableFieldsOmitEveryRecommendedHeader(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		DisableContentTypeOptions:    true,
		DisableFrameOptions:          true,
		DisableReferrerPolicy:        true,
		DisableXSSProtection:         true,
		DisableContentSecurityPolicy: true,
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest("GET", "/", nil))

	if len(response.Header) != 0 {
		t.Fatalf("headers = %v, want none", response.Header)
	}
}

// TestSecureHeadersSetsDefaultsOnHTTPS verifies recommended headers remain
// enabled on TLS requests without imposing a persistent HTTPS policy.
func TestSecureHeadersSetsDefaultsOnHTTPS(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware()(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))

	if response.Header.Get("X-Content-Type-Options") != "nosniff" || response.Header.Get("X-XSS-Protection") != "0" {
		t.Fatal("default headers missing")
	}

	if got := response.Header.Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("frame options = %q", got)
	}

	if got := response.Header.Get("Referrer-Policy"); got != "strict-origin-when-cross-origin" {
		t.Fatalf("referrer policy = %q", got)
	}

	if got := response.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Fatalf("csp = %q", got)
	}

	if _, present := response.Header["Strict-Transport-Security"]; present {
		t.Fatal("default HSTS header present on HTTPS")
	}

	if got := response.Header.Get("Permissions-Policy"); got != "" {
		t.Fatalf("permissions policy = %q", got)
	}
}

// TestSecureHeadersPreservesConfiguredValues verifies configured security headers.
func TestSecureHeadersPreservesConfiguredValues(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		FrameOptions: "SAMEORIGIN",
	}, {
		ContentSecurityPolicy:   "default-src 'self'",
		StrictTransportSecurity: "max-age=86400",
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))

	if response.Header.Get("X-Frame-Options") != "SAMEORIGIN" || response.Header.Get("Content-Security-Policy") != "default-src 'self'" {
		t.Fatal("configured headers missing")
	}

	if got := response.Header.Get("Strict-Transport-Security"); got != "max-age=86400" {
		t.Fatalf("hsts = %q", got)
	}
}

// TestSecureHeadersOmitsHSTSOnPlainHTTP checks that plain HTTP omits HSTS
// while retaining the default Content-Security-Policy header.
func TestSecureHeadersOmitsHSTSOnPlainHTTP(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		StrictTransportSecurity: "max-age=86400",
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest(http.MethodGet, "http://example.com/", nil))

	if got := response.Header.Get("Strict-Transport-Security"); got != "" {
		t.Fatalf("hsts = %q on plain HTTP", got)
	}

	if got := response.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Fatalf("csp = %q", got)
	}
}

// TestSecureHeadersSendsHSTSBehindTLSProxy checks that a request marked HTTPS
// by its forwarding proxy receives the configured HSTS policy.
func TestSecureHeadersSendsHSTSBehindTLSProxy(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		StrictTransportSecurity: "max-age=86400",
	})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	request.Header.Set("X-Forwarded-Proto", "https")

	response := router.Handler(handler).Record(request)

	if got := response.Header.Get("Strict-Transport-Security"); got != "max-age=86400" {
		t.Fatalf("hsts = %q", got)
	}
}

// TestSecureHeadersDefaultsOmitHSTSBehindTLSProxy verifies forwarded HTTPS
// detection alone does not opt a deployment into persistent browser policy.
func TestSecureHeadersDefaultsOmitHSTSBehindTLSProxy(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware()(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	request := httptest.NewRequest(http.MethodGet, "http://example.com/", nil)
	request.Header.Set("X-Forwarded-Proto", "https")

	response := router.Handler(handler).Record(request)

	if _, present := response.Header["Strict-Transport-Security"]; present {
		t.Fatal("default HSTS header present behind TLS proxy")
	}
}

// TestSecureHeadersLaterEmptyKeepsHSTS verifies a later literal with no HSTS
// value cannot remove an earlier opt-in policy.
func TestSecureHeadersLaterEmptyKeepsHSTS(t *testing.T) {
	t.Parallel()

	handler := secureheaders.Middleware({
		StrictTransportSecurity: "max-age=86400",
	}, {})(func(http.ResponseWriter, *http.Request) error {
		return nil
	})

	response := router.Handler(handler).Record(httptest.NewRequest(http.MethodGet, "https://example.com/", nil))

	if got := response.Header.Get("Strict-Transport-Security"); got != "max-age=86400" {
		t.Fatalf("hsts = %q", got)
	}
}
