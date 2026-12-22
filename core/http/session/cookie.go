package session

import (
	"net/http"
	"time"
)

// sameSiteModes maps supported configuration values to HTTP SameSite modes.
var sameSiteModes = map[string]http.SameSite{
	"":        http.SameSiteLaxMode,
	"default": http.SameSiteDefaultMode,
	"lax":     http.SameSiteLaxMode,
	"none":    http.SameSiteNoneMode,
	"strict":  http.SameSiteStrictMode,
}

// sameSiteMode converts a configuration value to an HTTP SameSite mode.
func sameSiteMode(value string) http.SameSite {
	mode, ok := sameSiteModes[value]

	if !ok {
		panic("session middleware: invalid SameSite value")
	}

	return mode
}

// setSessionCookie writes the cookie representing session.
func setSessionCookie(
	w http.ResponseWriter,
	config Options,
	sameSite http.SameSite,
	session *Session,
	ttl time.Duration,
) {
	http.SetCookie(w, &http.Cookie{
		Name:        config.Name,
		Value:       session.ID(),
		Path:        config.Path,
		Domain:      config.Domain,
		Expires:     session.ExpiresAt(),
		MaxAge:      int(ttl.Seconds()),
		Secure:      !config.AllowInsecure,
		HttpOnly:    true,
		SameSite:    sameSite,
		Partitioned: config.Partitioned,
	})
}

// expireSessionCookie tells the client to drop its session cookie.
func expireSessionCookie(w http.ResponseWriter, config Options, sameSite http.SameSite) {
	http.SetCookie(w, &http.Cookie{
		Name:        config.Name,
		Path:        config.Path,
		Domain:      config.Domain,
		MaxAge:      -1,
		Secure:      !config.AllowInsecure,
		HttpOnly:    true,
		SameSite:    sameSite,
		Partitioned: config.Partitioned,
	})
}
