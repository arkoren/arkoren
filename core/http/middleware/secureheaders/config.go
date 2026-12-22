package secureheaders

import (
	"cmp"

	"arkoren.dev/core/options"
)

// Recommended values applied by [Middleware] to a header whose [Options] field
// is empty and whose Disable field is false.
const (
	// defaultContentTypeOptions stops browsers from sniffing MIME types.
	defaultContentTypeOptions = "nosniff"

	// defaultFrameOptions forbids framing by any origin.
	defaultFrameOptions = "DENY"

	// defaultReferrerPolicy limits the referrer sent across origins.
	defaultReferrerPolicy = "strict-origin-when-cross-origin"

	// defaultXSSProtection turns the legacy XSS auditor off, the current OWASP
	// recommendation.
	defaultXSSProtection = "0"

	// defaultContentSecurityPolicy forbids framing, matching defaultFrameOptions.
	defaultContentSecurityPolicy = "frame-ancestors 'none'"
)

// Options selects the security headers set by [Middleware]. An empty value
// keeps the recommended header, or no header where there is no recommendation
// (HSTS and Permissions-Policy); the matching Disable field omits a
// recommended header instead. When several literals are passed, each non-zero
// field of a later one replaces the earlier value (see [options.Merge]), so a
// Disable field once true stays true: Disable always wins over a value.
//
// Example:
//
//	r := router.New()
//	r.Use(secureheaders.Middleware({
//		ContentSecurityPolicy:   "default-src 'self'; frame-ancestors 'none'",
//		StrictTransportSecurity: "max-age=86400",
//		DisableXSSProtection:    true,
//	}))
type Options struct {
	// ContentTypeOptions is the X-Content-Type-Options value, which prevents
	// MIME-type sniffing. The default is "nosniff".
	ContentTypeOptions string

	// DisableContentTypeOptions omits the X-Content-Type-Options header.
	DisableContentTypeOptions bool

	// FrameOptions is the X-Frame-Options value, which protects against
	// clickjacking by restricting iframe embedding. The default is "DENY".
	FrameOptions string

	// DisableFrameOptions omits the X-Frame-Options header.
	DisableFrameOptions bool

	// ReferrerPolicy is the Referrer-Policy value, which limits referrer
	// information sent with requests. The default is
	// "strict-origin-when-cross-origin".
	ReferrerPolicy string

	// DisableReferrerPolicy omits the Referrer-Policy header.
	DisableReferrerPolicy bool

	// XSSProtection is the X-XSS-Protection value. The default, "0", disables
	// the legacy XSS auditor, which is the current OWASP recommendation: the
	// auditor has been removed from modern browsers and can introduce XSS
	// vulnerabilities when enabled.
	XSSProtection string

	// DisableXSSProtection omits the X-XSS-Protection header.
	DisableXSSProtection bool

	// StrictTransportSecurity is the Strict-Transport-Security (HSTS) value,
	// which forces HTTPS for subsequent requests. It is sent only on HTTPS
	// requests, including those a proxy marks with "X-Forwarded-Proto: https".
	// The default, empty, omits HSTS until the application deliberately
	// selects its deployment policy; there is no Disable field because there
	// is nothing to disable. Omitting the header does not clear a browser's
	// cached policy. Add includeSubDomains only when every subdomain serves
	// HTTPS, and preload only after reviewing browser preload requirements and
	// removal constraints.
	StrictTransportSecurity string

	// ContentSecurityPolicy is the Content-Security-Policy value, which
	// mitigates XSS and data-injection attacks. The default only forbids
	// framing ("frame-ancestors 'none'"), matching FrameOptions; extend it for
	// your application.
	ContentSecurityPolicy string

	// DisableContentSecurityPolicy omits the Content-Security-Policy header.
	DisableContentSecurityPolicy bool

	// PermissionsPolicy is the Permissions-Policy value, which restricts
	// browser feature access (camera, mic, etc.). The default, empty, omits
	// the header.
	PermissionsPolicy string
}

// headers is the completed header set: an empty value means the header is not
// sent. It exists so request handling needs no knowledge of defaults or Disable
// fields.
type headers struct {
	// contentTypeOptions is the X-Content-Type-Options value.
	contentTypeOptions string

	// frameOptions is the X-Frame-Options value.
	frameOptions string

	// referrerPolicy is the Referrer-Policy value.
	referrerPolicy string

	// xssProtection is the X-XSS-Protection value.
	xssProtection string

	// strictTransportSecurity is the Strict-Transport-Security value.
	strictTransportSecurity string

	// contentSecurityPolicy is the Content-Security-Policy value.
	contentSecurityPolicy string

	// permissionsPolicy is the Permissions-Policy value.
	permissionsPolicy string
}

// complete merges layers, applies the recommended value to every enabled header
// left empty and drops every disabled one.
func complete(layers []Options) headers {
	settings := options.Merge(layers)

	return headers{
		contentTypeOptions:      choose(settings.DisableContentTypeOptions, settings.ContentTypeOptions, defaultContentTypeOptions),
		frameOptions:            choose(settings.DisableFrameOptions, settings.FrameOptions, defaultFrameOptions),
		referrerPolicy:          choose(settings.DisableReferrerPolicy, settings.ReferrerPolicy, defaultReferrerPolicy),
		xssProtection:           choose(settings.DisableXSSProtection, settings.XSSProtection, defaultXSSProtection),
		strictTransportSecurity: settings.StrictTransportSecurity,
		contentSecurityPolicy:   choose(settings.DisableContentSecurityPolicy, settings.ContentSecurityPolicy, defaultContentSecurityPolicy),
		permissionsPolicy:       settings.PermissionsPolicy,
	}
}

// choose returns the header value to send: empty when disabled, otherwise value
// or, when that is empty, the recommended fallback.
func choose(disabled bool, value, fallback string) string {
	if disabled {
		return ""
	}

	return cmp.Or(value, fallback)
}
