package request

import (
	"net/http"

	"arkoren.dev/core/http/session"
	"arkoren.dev/core/options"
)

// SessionOptions selects which session bridge one [Session] or [MustSession]
// call reads. Cookie and lifetime policy belongs to session.Middleware, not to
// request lookup. When a call receives several literals, a later non-zero
// Handle replaces an earlier one (see [options.Merge]).
//
// Example:
//
//	current, ok := request.Session(r, {
//		Handle: applicationSession,
//	})
//	if !ok {
//		return session.ErrNoSession
//	}
//	_ = current
type SessionOptions struct {
	// Handle selects the bridge configured with session.Builder.Handle. The zero
	// Handle, the default, reads the default session context. A missing
	// selected session never falls back to another handle or the default. Use
	// it rather than middleware construction settings when several stores share
	// one request.
	Handle session.Handle
}

// Session returns the session stored on the request by session.Middleware.
// The boolean reports whether a session was found. Options only select a
// handle through [SessionOptions.Handle]; zero selects the default. A stored nil
// pointer is absent. No session is created, no fallback is attempted, and the
// request is not mutated.
//
// Example:
//
//	current, ok := request.Session(r)
//	if !ok {
//		return session.ErrNoSession
//	}
//	if err := current.Put(session.NewField[string]("theme"), "dark"); err != nil {
//		return err
//	}
func Session(r *http.Request, layers ...SessionOptions) (*session.Session, bool) {
	settings := options.Merge(layers)

	return session.FromContextFor(r.Context(), settings.Handle)
}

// MustSession is like [Session] but panics with [session.ErrNoSession] when
// no session is found. It resolves the per-call options once through Session.
//
// Example:
//
//	current := request.MustSession(r)
//	if err := current.Put(session.NewField[string]("theme"), "dark"); err != nil {
//		return err
//	}
func MustSession(r *http.Request, layers ...SessionOptions) *session.Session {
	if value, ok := Session(r, layers...); ok {
		return value
	}

	panic(session.ErrNoSession)
}
