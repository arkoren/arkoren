package secureheaders

import (
	"net/http"

	"arkoren.dev/core/http/router"
)

// Middleware returns middleware that sets HTTP security response
// headers from the configuration. Recommended framing, content-type, referrer,
// legacy XSS and Content-Security-Policy headers are set by default and omitted
// with their Disable field; HSTS and Permissions-Policy are set only when
// [Options] gives them a value. Skipping a header does not remove a value set
// by another handler or proxy.
//
// Example:
//
//	r := router.New()
//	r.Use(secureheaders.Middleware({
//		FrameOptions: "SAMEORIGIN",
//	}))
func Middleware(layers ...Options) router.Middleware {
	config := complete(layers)

	return func(next router.Handler) router.Handler {
		return func(writer http.ResponseWriter, request *http.Request) error {
			setConfiguredHeader(writer, "X-Content-Type-Options", config.contentTypeOptions)
			setConfiguredHeader(writer, "X-Frame-Options", config.frameOptions)
			setConfiguredHeader(writer, "Referrer-Policy", config.referrerPolicy)
			setConfiguredHeader(writer, "X-XSS-Protection", config.xssProtection)

			if secure(request) {
				setConfiguredHeader(writer, "Strict-Transport-Security", config.strictTransportSecurity)
			}

			setConfiguredHeader(writer, "Content-Security-Policy", config.contentSecurityPolicy)
			setConfiguredHeader(writer, "Permissions-Policy", config.permissionsPolicy)

			return next(writer, request)
		}
	}
}

// secure reports whether request arrived over HTTPS. Browsers ignore HSTS on
// plain HTTP, so trusting a spoofed X-Forwarded-Proto has no effect.
func secure(request *http.Request) bool {
	return request.TLS != nil || request.Header.Get("X-Forwarded-Proto") == "https"
}

// setConfiguredHeader writes value when it is configured and nonempty.
func setConfiguredHeader(writer http.ResponseWriter, name string, value string) {
	if value != "" {
		writer.Header().Set(name, value)
	}
}
