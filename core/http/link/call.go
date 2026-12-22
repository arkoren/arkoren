package link

import (
	"fmt"
	"net/http"
	"slices"

	"arkoren.dev/core/options"
)

// callConfig holds the per-call settings completed from [CallOptions].
type callConfig struct {
	// binding is the value covered by the signature when bound is set.
	binding []byte

	// bound reports that a [Binding] was applied. It separates an empty
	// binding from no binding, so a missing value never matches a bound link.
	bound bool
}

// Binding is a value covered by a link's signature, so the link verifies only
// when the verifier supplies the same value again. The zero Binding means no
// binding. Build one with [NewBinding]; the empty value is a binding like any
// other, which is why a plain byte slice cannot express it.
type Binding struct {
	// value is the private copy of the bound bytes.
	value []byte

	// set separates the zero Binding from a binding of empty bytes.
	set bool
}

// NewBinding returns a [Binding] that covers value with the signature. Use it
// for server-side state that should revoke links when it changes, such as a
// password hash or an updated-at timestamp: every link issued before the change
// stops verifying without any stored list of revoked links.
//
// Pass the same binding to the signing call and to every [Signer.Verify],
// [Signer.Consume], and [Signer.Inspect] call for the link. A wrong or missing
// binding, and a binding on a link signed without one, returns
// [ErrInvalidSignature], which reveals nothing about which part failed. An
// empty or nil value is a binding like any other, distinct from no binding, so
// a lookup that returned no hash never verifies an unbound link. Links signed
// without a binding keep verifying without one.
//
// The value is copied and only its SHA-256 digest enters the signed text, so
// the link never discloses it. Use [MiddlewareOptions.BindRequest] with
// [Middleware].
//
// Example:
//
//	binding := link.NewBinding(user.PasswordHash)
//	signed, err := signer.Temporary("/reset?user=42", time.Hour, {
//		Binding: binding,
//	})
//	if err != nil {
//		return err
//	}
//	if err := signer.Verify(signed, {
//		Binding: binding,
//	}); err != nil {
//		return err
//	}
func NewBinding(value []byte) Binding {
	return Binding{value: slices.Clone(value), set: true}
}

// CallOptions changes one call to a [Signer] method, rather than the published
// signer. It is the optional trailing literal of Sign, Temporary, Verify,
// Consume, Inspect and their URL forms. When several literals are passed, a
// later non-zero field replaces the earlier one.
//
// Example:
//
//	err := signer.Verify(rawURL, {
//		Binding: link.NewBinding(user.PasswordHash),
//	})
//	if err != nil {
//		return err
//	}
type CallOptions struct {
	// Binding covers a value with the signature; see [NewBinding]. The default,
	// the zero Binding, signs and verifies without one.
	Binding Binding
}

// newCall completes the per-call settings from layers.
func newCall(layers []CallOptions) callConfig {
	binding := options.Merge(layers).Binding

	return callConfig{binding: binding.value, bound: binding.set}
}

// MiddlewareOptions configures [Middleware]. Every field is optional. When
// several literals are passed, a later non-zero field replaces the earlier one.
//
// Example:
//
//	r.Use(link.Middleware(signer, {
//		BindRequest: loadBinding,
//	}))
type MiddlewareOptions struct {
	// BindRequest makes [Middleware] verify links signed with a [Binding],
	// taking the binding from the function for each request. Typically it
	// reads the account the link names and returns its current password hash
	// or update time.
	//
	// The function runs before the signature is checked, so everything it
	// reads from the request is untrusted: look the record up by a value from
	// the URL, but do not treat that value as proof of anything. An error
	// rejects the link with [ErrLinkRejected], as does a missing record. The
	// returned problem retains the cause; the [Rejected] event and response
	// body do not contain it. Applications must redact the cause before
	// logging it. Every request is verified with a binding, so BindRequest
	// cannot accept links signed without one. The default, nil, verifies
	// links signed without a binding. The function and its captures remain
	// shared and run only at request time.
	BindRequest func(*http.Request) ([]byte, error)
}

// bindRequest returns the call settings for request using derive.
func bindRequest(derive func(*http.Request) ([]byte, error), request *http.Request) (callConfig, error) {
	value, err := derive(request)

	if err != nil {
		return callConfig{}, fmt.Errorf("derive link binding: %w", err)
	}

	return callConfig{binding: slices.Clone(value), bound: true}, nil
}
