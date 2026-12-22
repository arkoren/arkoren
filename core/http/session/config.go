package session

import (
	"cmp"
	"encoding/json/jsontext"
	"strings"
	"time"

	"arkoren.dev/core/event"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/cache"
)

// Options configures [Middleware]: the cookie, the stored records, the
// lifetimes and the reporting. Every field is optional and its zero value
// selects the default named on the field. When several literals are passed, a
// later non-zero field replaces the earlier one (see [options.Merge]), so a
// field cannot be reset to its zero value by a later literal.
//
// Example:
//
//	r := router.New()
//	r.Use(session.Middleware(store, {
//		TTL:         time.Hour,
//		MaxLifetime: 12 * time.Hour,
//	}))
type Options struct {
	// Name is the cookie name sent to the client. The default, empty, is
	// "__Host-arkoren.session" when the cookie is Secure, has Path=/ and no
	// Domain, and "arkoren.session" otherwise. An explicit name is never
	// altered.
	Name string

	// Namespace names raw JSON session records. Lifetime policy is independent
	// of its TTL and always overrides it for writes and tombstones. The
	// default, the zero namespace, is "arkoren:session"; a literal cannot tell
	// an explicit zero namespace from an omitted one. An invalid namespace
	// built with [cache.NewNamespace] makes [Middleware] panic.
	Namespace cache.Namespace[jsontext.Value]

	// Path restricts the cookie to the given URL path prefix. The default is
	// "/".
	Path string

	// Domain restricts the cookie to the given domain. The default, empty,
	// sends a host-only cookie.
	Domain string

	// AllowInsecure explicitly permits cookies over HTTP by omitting the Secure
	// attribute. The default, false, makes every cookie Secure. This is
	// intended only for local development; production deployments should
	// leave it false. Cookies are always HttpOnly.
	AllowInsecure bool

	// SameSite controls cross-site cookie behavior. Supported values are
	// "lax", "strict", "none", and "default". The default, empty, is "lax".
	// Any other value makes [Middleware] panic.
	SameSite string

	// Partitioned enables the CHIPS partitioned cookie attribute. The default,
	// false, leaves cookies unpartitioned.
	Partitioned bool

	// TTL is the idle lifetime from creation or renewal. A positive
	// MaxLifetime caps the resulting expiry at the original absolute
	// deadline. The default, zero, is [DefaultTTL]; a negative value makes
	// [Middleware] panic.
	TTL time.Duration

	// MaxLifetime is the absolute maximum duration a session may exist from
	// its initial creation, regardless of activity. It caps initial expiry,
	// renewal, and application-selected expiry, and an expired absolute
	// deadline discards later saves and cookies rather than granting a fresh
	// lifetime to the same authenticated state. The default, zero, is
	// [DefaultMaxLifetime]; exactly -1 disables the maximum. Any other
	// negative value keeps the default.
	MaxLifetime time.Duration

	// ExpirationDelta is the remaining-time threshold at which an active
	// session is automatically extended by a full TTL, still capped by
	// MaxLifetime. The default, zero, is [DefaultExpirationDelta]; exactly -1
	// disables near-expiry renewal. Any other negative value keeps the
	// default.
	ExpirationDelta time.Duration

	// Handle selects the request bridge populated by this middleware,
	// independently of cookie and storage policy. The default, the zero
	// Handle, is the one read by [FromContext]. It does not change cookie
	// names, storage namespaces, or lifetime; configure those separately for
	// independent stores.
	Handle Handle

	// ErrorHandler is called when internal session operations fail, in
	// addition to [PersistFailed]. The default, nil, discards the errors.
	ErrorHandler func(error)

	// PersistenceTimeout bounds primary session persistence operations before
	// response headers are written. Lease release ignores request
	// cancellation but has a separate ten-second best-effort cleanup deadline;
	// release failure falls back to lease expiry. These bounds require the
	// cache driver to honor its context and do not bound application error or
	// event callbacks. The default, zero, is five seconds; a negative value
	// makes [Middleware] panic.
	PersistenceTimeout time.Duration

	// Events receives [Expired], [Destroyed], and [PersistFailed]. The
	// default, nil, publishes nothing.
	Events *event.Bus
}

const (
	// HostPrefix makes browsers accept the cookie only when it is Secure, has
	// Path=/ and no Domain (RFC 6265bis), so sibling subdomains cannot set it.
	// [Middleware] panics when the configuration cannot satisfy these rules.
	//
	//	session.Middleware(store, {
	//		Name: session.HostPrefix + "arkoren.session",
	//	})
	HostPrefix = "__Host-"

	// SecurePrefix makes browsers accept the cookie only when it is Secure. It
	// still allows Domain, so sessions can be shared across subdomains.
	//
	//	session.Middleware(store, {
	//		Name:   session.SecurePrefix + "arkoren.session",
	//		Domain: "example.com",
	//	})
	SecurePrefix = "__Secure-"

	// DefaultCookie is the base session cookie name. When no name is set,
	// [Middleware] uses it with the [HostPrefix] prefix, or bare when the
	// configuration cannot satisfy that prefix (see [Options.Name]).
	//
	// Example: name := session.HostPrefix + session.DefaultCookie
	DefaultCookie = "arkoren.session"

	// DefaultTTL is the default total session lifetime.
	// It is an idle lifetime; a positive maximum can cap the resulting expiry.
	//
	// Example:
	//
	//	_ = session.Middleware(store, {
	//		TTL: session.DefaultTTL,
	//	})
	DefaultTTL = 2 * time.Hour

	// DefaultMaxLifetime is the default absolute maximum session age.
	// It remains anchored at original creation across regeneration and renewal.
	//
	// Example:
	//
	//	_ = session.Middleware(store, {
	//		MaxLifetime: session.DefaultMaxLifetime,
	//	})
	DefaultMaxLifetime = 24 * time.Hour

	// DefaultExpirationDelta is the default remaining-time threshold that triggers
	// automatic session extension.
	//
	// Example:
	//
	//	_ = session.Middleware(store, {
	//		ExpirationDelta: session.DefaultExpirationDelta,
	//	})
	DefaultExpirationDelta = 15 * time.Minute

	// defaultPersistenceTimeout bounds session storage before headers are
	// written.
	defaultPersistenceTimeout = 5 * time.Second
)

// complete merges layers, validates the merged value and fills every zero
// field with its default. Only -1 keeps MaxLifetime and ExpirationDelta
// disabled; any other negative value selects the default. A negative TTL or
// PersistenceTimeout, an invalid Namespace and a prefixed cookie name the
// attributes cannot satisfy panic: a literal cannot repair them
// later, and publishing them would weaken the session.
func complete(layers []Options) Options {
	settings := options.Merge(layers)

	if settings.Namespace == (cache.Namespace[jsontext.Value]{}) {
		settings.Namespace = cache.NewNamespace[jsontext.Value]("arkoren:session")
	}

	if err := settings.Namespace.Err(); err != nil {
		panic("session: invalid namespace: " + err.Error())
	}

	validateDurations(settings)

	settings.Path = cmp.Or(settings.Path, "/")

	if settings.Name == "" {
		settings.Name = DefaultCookie

		if !settings.AllowInsecure && settings.Domain == "" && settings.Path == "/" {
			settings.Name = HostPrefix + DefaultCookie
		}
	}

	validatePrefix(settings)

	settings.SameSite = cmp.Or(settings.SameSite, "lax")

	settings.TTL = cmp.Or(settings.TTL, DefaultTTL)
	settings.PersistenceTimeout = cmp.Or(settings.PersistenceTimeout, defaultPersistenceTimeout)
	settings.MaxLifetime = disabledOrDefault(settings.MaxLifetime, DefaultMaxLifetime)
	settings.ExpirationDelta = disabledOrDefault(settings.ExpirationDelta, DefaultExpirationDelta)

	return settings
}

// disabledOrDefault keeps value when it is positive or exactly -1 (disabled)
// and returns fallback for zero and every other negative value.
func disabledOrDefault(value, fallback time.Duration) time.Duration {
	if value > 0 || value == -1 {
		return value
	}

	return fallback
}

// validateDurations rejects final policies that cannot create a live session or
// allow any persistence work. Zero values were already defaulted; negative
// maximum age and renewal windows intentionally remain valid disabled settings.
func validateDurations(config Options) {
	if config.TTL < 0 {
		panic("session: TTL must be positive")
	}

	if config.PersistenceTimeout < 0 {
		panic("session: PersistenceTimeout must be positive")
	}
}

// validatePrefix panics when the cookie attributes violate the rules of a
// [HostPrefix] or [SecurePrefix] name.
func validatePrefix(config Options) {
	host := strings.HasPrefix(config.Name, HostPrefix)

	if !host && !strings.HasPrefix(config.Name, SecurePrefix) {
		return
	}

	if config.AllowInsecure {
		panic("session: " + config.Name + " requires a Secure cookie; leave AllowInsecure false")
	}

	if host && (config.Domain != "" || config.Path != "/") {
		panic("session: " + HostPrefix + " names require Path=/ and no Domain")
	}
}

// tombstoneTTL preserves bounded retirement-marker retention: the absolute
// lifetime, or idle TTL when the maximum is disabled. Missing original records
// also reject guarded saves, so retention need not outlive every pending writer.
func tombstoneTTL(config Options) time.Duration {
	if config.MaxLifetime > 0 {
		return config.MaxLifetime
	}

	return config.TTL
}
