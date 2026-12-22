package session

import (
	"context"
	"net/http"
	"strings"
	"time"

	"arkoren.dev/core/http/router"
	"arkoren.dev/core/http/session/internal/persistence"
	"arkoren.dev/core/internal/hook"
	"arkoren.dev/core/service/cache"
)

// middlewareRuntime holds the request-time settings derived from [Options].
type middlewareRuntime struct {
	// Handle selects the request bridge populated by this middleware.
	Handle Handle

	// ErrorHandler is an optional callback invoked when internal session
	// operations fail. When nil, errors are silently discarded.
	ErrorHandler func(error)

	// PersistenceTimeout bounds primary persistence before response headers,
	// not the independent best-effort lease-release budget. Zero defaults to
	// five seconds.
	PersistenceTimeout time.Duration
}

// expectedSessionIDLength is the expected length of a valid session ID.
const expectedSessionIDLength = 43

// validSessionID reports whether id is exactly 43 base64url characters.
func validSessionID(id string) bool {
	if len(id) != expectedSessionIDLength {
		return false
	}

	for _, character := range []byte(id) {
		valid := character >= 'a' && character <= 'z' ||
			character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' ||
			character == '-' || character == '_'

		if !valid {
			return false
		}
	}

	return true
}

// cookieValue returns the named cookie value or an empty string.
func cookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)

	if err != nil {
		return ""
	}

	return cookie.Value
}

// currentSession loads an existing session from the cookie-provided ID or creates
// a fresh one when no valid session is found.
func currentSession(r *http.Request, driver sessionStore, config Options) (*Session, error) {
	id := cookieValue(r, config.Name)

	if id == "" || !validSessionID(id) {
		return newSession(config)
	}

	// An unknown ID starts a fresh session; a storage failure is an error, so
	// an outage does not silently log every user out.
	session, found, err := driver.get(r.Context(), id)

	if err != nil {
		return nil, err
	}

	if !found {
		return newSession(config)
	}

	return usableSession(r, driver, config, id, session)
}

// newSession creates a fresh session using the configured lifetime. It
// starts unchanged, so it is stored and gets a cookie only once the handler
// writes to it; clients that never use the session create no records.
func newSession(config Options) (*Session, error) {
	session := New(time.Now().Add(config.TTL), map[string]any{})
	session.Extend(boundedSessionExpiry(config, session.CreatedAt(), session.ExpiresAt()))
	session.MarkAsUnchanged()

	return session, nil
}

// usableSession returns session when it remains valid or replaces it otherwise.
func usableSession(
	r *http.Request,
	driver sessionStore,
	config Options,
	id string,
	session *Session,
) (*Session, error) {
	if sessionExpired(config, session) {
		// Expired sessions are rejected regardless of whether best-effort deletion succeeds.
		_ = driver.Delete(r.Context(), id)

		config.Events.Emit(r.Context(), Expired, ExpiredEvent{
			CreatedAt: session.CreatedAt(),
			ExpiresAt: session.ExpiresAt(),
		})

		return newSession(config)
	}

	session.MarkAsUnchanged()

	return session, nil
}

// sessionExpired reports whether session cannot be reused.
func sessionExpired(config Options, session *Session) bool {
	if session.HasExpired() {
		return true
	}

	return config.MaxLifetime > 0 && time.Since(session.CreatedAt()) >= config.MaxLifetime
}

// Middleware returns session middleware configured with the given driver and
// configuration.
//
// Changes are saved just before the response status is written, and never
// for 5xx responses, so a failing handler does not persist partial state.
// Concurrent requests of one client normally save their own copy in lease
// order (last-write-wins), but a retired session cannot be revived: destroying a
// session, or replacing its ID by regeneration (logout, login), overwrites
// the old record with a tombstone that lives for [Options.MaxLifetime]. A
// tombstoned ID loads as a fresh session, and a request that loaded the
// session before it was retired re-reads its record before saving and drops
// the save, without a cookie, when the record is gone or tombstoned.
//
// A loaded session's save atomically compares the exact re-read original
// record and writes the current ID using cache.Driver.CompareAndPut. This
// also guards regenerated IDs: a tombstone or missing original rejects the
// write without issuing a cookie. A changed guard drops the save as well.
// Per-ID ten-second cache leases reduce conflicts but do not provide the
// correctness guarantee; expiry cannot let a pending save bypass retirement.
// Only changed loaded sessions and retirement take a lease. Acquisition or
// storage failures within [Options.PersistenceTimeout] are persistence errors.
// Retiring an old ID does not revoke a different ID committed before retirement.
// Upgrade all writers and drain older requests before relying on this fencing;
// unguarded writes or restoring an old live record bypass it. Keys and JSON
// representations are unchanged.
// Initial and renewed expiry never exceed the original absolute deadline;
// a handler that reaches it cannot publish another session record or cookie.
// Lease cleanup can use an additional ten seconds independently of persistence
// cancellation, provided the backend honors its cleanup context.
// Changes are not saved on hijacked connections such as WebSocket upgrades.
//
// Sessions are stored as JSON records in the configured namespace, joined with
// the session ID, so any cache driver works as the session store. A missing
// record starts a fresh session; any other cache error fails the request.
// Construction panics for a negative TTL or PersistenceTimeout, an invalid
// Namespace, an invalid SameSite and a cookie name whose prefix the cookie
// attributes cannot satisfy. Only -1 disables MaxLifetime and ExpirationDelta;
// zero and every other negative value select their defaults.
//
// Example:
//
//	routes.Use(session.Middleware(store, {
//		Namespace: cache.NewNamespace[jsontext.Value]("app.sessions"),
//	}))
func Middleware(store *cache.Cache, layers ...Options) router.Middleware {
	config := complete(layers)

	runtime := middlewareRuntime{
		Handle:             config.Handle,
		ErrorHandler:       config.ErrorHandler,
		PersistenceTimeout: config.PersistenceTimeout,
	}
	sameSite := sameSiteMode(config.SameSite)

	return sessionHandler(sessionStore{
		Store: persistence.Store{Driver: store.Driver(), Locks: store, Space: config.Namespace},
	}, config, runtime, sameSite)
}

// sessionHandler creates middleware with normalized session settings.
func sessionHandler(
	driver sessionStore,
	config Options,
	runtime middlewareRuntime,
	sameSite http.SameSite,
) router.Middleware {
	return func(next router.Handler) router.Handler {
		return func(w http.ResponseWriter, r *http.Request) error {
			session, err := currentSession(r, driver, config)

			if err != nil {
				return err
			}

			registry, ok := hook.FromContext(r.Context())

			if !ok {
				panic(hook.ErrNoHooks)
			}

			registry.BeforeWriteHeader(persistSession(w, r, session, driver, config, runtime, sameSite))

			ctx := NewContextFor(r.Context(), runtime.Handle, session)

			return next(w, r.WithContext(ctx))
		}
	}
}

// renewSession chooses the configured idle renewal, caps it at the original
// absolute deadline, then applies only a real expiry change. A capped no-op must
// not mark an otherwise unused new session dirty or cause unnecessary cookies.
func renewSession(config Options, session *Session) {
	expired := session.HasExpired()
	expiresAt := session.ExpiresAt()

	if expired {
		session.Regenerate()
	}

	if expired || session.ExpiresSoon(config.ExpirationDelta) {
		expiresAt = time.Now().Add(config.TTL)
	}

	expiresAt = boundedSessionExpiry(config, session.CreatedAt(), expiresAt)

	if !expiresAt.Equal(session.ExpiresAt()) {
		session.Extend(expiresAt)
	}
}

// boundedSessionExpiry caps an initial, renewed, or application-selected expiry
// at the original absolute deadline. A disabled maximum leaves expiry alone.
// The calculation has no side effects, so a capped no-op does not become a
// mutation. A past result is deliberately retained for expiry rejection.
func boundedSessionExpiry(config Options, createdAt, expiresAt time.Time) time.Time {
	if config.MaxLifetime <= 0 {
		return expiresAt
	}

	deadline := createdAt.Add(config.MaxLifetime)

	if expiresAt.After(deadline) {
		return deadline
	}

	return expiresAt
}

// reportPersistenceError publishes [PersistFailed] and calls the optional
// error callback for a non-nil err; a nil err does nothing. The event gets
// ctx's values without its deadline, which a timed-out save has already
// exhausted.
func reportPersistenceError(
	ctx context.Context,
	r *http.Request,
	config Options,
	runtime middlewareRuntime,
	operation string,
	err error,
) {
	if err == nil {
		return
	}

	config.Events.Emit(context.WithoutCancel(ctx), PersistFailed, PersistFailedEvent{
		Operation: operation,
		Method:    r.Method,
		Path:      sessionEventPath(r),
	})

	if runtime.ErrorHandler != nil {
		runtime.ErrorHandler(err)
	}
}

// sessionEventPath returns a registered pattern without its method prefix,
// never an expanded URL path. Direct Handler use without a matched pattern
// returns empty, rather than disclosing untrusted path parameters or queries.
func sessionEventPath(r *http.Request) string {
	_, path, found := strings.Cut(r.Pattern, " ")

	if found {
		return path
	}

	return r.Pattern
}
