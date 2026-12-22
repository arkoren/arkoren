package cache

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"arkoren.dev/core/options"
)

// Namespace is an immutable literal prefix and write policy for typed keys.
// Names are opaque bytes: no escaping, splitting, or normalization occurs.
// A zero Namespace is invalid. Use Name explicitly when inspecting identities;
// ordinary formatting and structured logging redact them.
//
//	users := cache.NewNamespace[string]("users")
//	key := users.Key("42") // key.Name() == "users:42"
type Namespace[T any] struct {
	// name is the exact published prefix.
	name string
	// separator joins the next child, not existing portions of name.
	separator string
	// policy stores the inherited write lifetime and first error.
	policy policy
	// _ makes different value instantiations nonconvertible without storage.
	_ [0]*T
}

// Key identifies a JSON value of T and its write lifetime. TTL is policy, not
// identity: different policies can address the same stored entry. The zero
// value is invalid; NewKey can deliberately address an empty identity.
// Formatting and logging redact identities; Name is the explicit escape hatch.
//
//	key := cache.NewKey[string]("application.version")
//	value, err := store.Get(ctx, key)
//	if err != nil {
//		return err
//	}
//	_ = value
type Key[T any] struct {
	// name is the exact driver identity, including a deliberately empty name.
	name string
	// policy stores the write lifetime and first declaration error.
	policy policy
	// valid distinguishes a constructed empty key from a zero Key.
	valid bool
	// _ prevents conversion to a different value instantiation without storage.
	_ [0]*T
}

// policy holds what keys and namespaces share: the write lifetime and the
// first declaration error. It never carries an identity, so errors built from
// it cannot leak names.
type policy struct {
	// ttl is the write lifetime; zero means no expiration.
	ttl time.Duration
	// err preserves the first invalid declaration without exposing identities.
	err error
}

// KeyOptions configures [NewKey], [Namespace.Key] and [Key.Derive]. It changes
// only the write lifetime, never the identity. Later literals replace earlier
// fields as [options.Merge] describes.
//
//	key := cache.NewKey[string]("version", {
//		TTL: time.Minute,
//	})
//	_ = key.TTL()
type KeyOptions struct {
	// TTL is the write lifetime. Zero keeps the inherited lifetime, which is no
	// expiry for a standalone key and the namespace's TTL for a namespaced one.
	// A literal cannot reset a lifetime to zero; declare the key without a TTL
	// instead. A negative value keeps the key invalid with an error wrapping
	// [ErrInvalidTTL], even if a later literal supplies a valid lifetime. It is
	// never read as "no expiry": a lifetime computed from a deadline that has
	// already passed must not turn into a value that lives forever.
	TTL time.Duration
}

// NamespaceOptions configures [NewNamespace], [Namespace.Subnamespace] and
// [Namespace.Derive]. Later literals replace earlier fields as [options.Merge]
// describes.
//
//	users := cache.NewNamespace[string]("users", {
//		TTL:       time.Minute,
//		Separator: "/",
//	})
//	_ = users.Key("42") // users/42
type NamespaceOptions struct {
	// TTL is the write lifetime inherited by future keys and subnamespaces.
	// Zero keeps the inherited lifetime (no expiry for a new namespace) and a
	// literal cannot reset it to zero. A negative value keeps the namespace
	// invalid with an error wrapping [ErrInvalidTTL]; it is never read as "no
	// expiry", so a lifetime computed from a deadline that has already passed
	// cannot make keys live forever.
	TTL time.Duration

	// Separator is the literal string that joins the next child to the name.
	// Empty keeps the inherited separator, which is ":" for a new namespace.
	// It changes only future children, never the existing name.
	Separator string

	// DisableSeparator joins future children by plain concatenation instead of
	// with a separator. It takes precedence over Separator, and the choice is
	// inherited by derived namespaces and subnamespaces. Use it when the prefix
	// already ends in its own delimiter, such as "users:".
	DisableSeparator bool
}

// NewNamespace declares a nonempty literal prefix with separator ":" and no
// expiry by default. Invalid declarations retain ErrInvalidKey or ErrInvalidTTL
// for validation at use. To retain identities created with the former dot
// default, set Separator to ".". Existing entries are not renamed or read
// through aliases; prefix bytes and standalone NewKey identities stay unchanged.
//
//	users := cache.NewNamespace[string]("users")
//	_ = users.Key("42")
func NewNamespace[T any](name string, layers ...NamespaceOptions) Namespace[T] {
	space := Namespace[T]{name: name, separator: ":"}

	if name == "" {
		space.policy.err = ErrInvalidKey
	}

	return space.Derive(layers...)
}

// NewKey declares a standalone typed key with an exact physical name. It does
// not join, normalize, or validate the name's bytes; an explicit empty name is
// valid. The default TTL is zero (no expiry); a negative lifetime invalidates
// the key.
//
//	key := cache.NewKey[string]("application.version", {
//		TTL: time.Minute,
//	})
//	if err := store.Put(ctx, key, "v1"); err != nil {
//		return err
//	}
func NewKey[T any](exact string, layers ...KeyOptions) Key[T] {
	return (Key[T]{name: exact, valid: true}).Derive(layers...)
}

// apply sets the write lifetime unless ttl is zero, which keeps the inherited
// one. A negative ttl records the first error, which a later valid lifetime
// does not clear.
func (settings *policy) apply(ttl time.Duration) {
	if ttl == 0 {
		return
	}

	settings.ttl = ttl

	if ttl < 0 && settings.err == nil {
		settings.err = fmt.Errorf("cache key lifetime: %w", ErrInvalidTTL)
	}
}

// Derive copies this namespace and applies the literals without reapplying
// defaults. Inherited errors remain sticky. Zero fields keep the inherited
// value, so a literal cannot clear a TTL.
//
//	base := cache.NewNamespace[string]("users")
//	local := base.Derive({
//		TTL: time.Minute,
//	})
//	_ = local.Key("42")
func (space Namespace[T]) Derive(layers ...NamespaceOptions) Namespace[T] {
	settings := options.Merge(layers)

	if space.name == "" && space.policy.err == nil {
		space.policy.err = ErrInvalidKey
	}

	space.policy.apply(settings.TTL)

	if settings.DisableSeparator {
		space.separator = ""
	} else if settings.Separator != "" {
		space.separator = settings.Separator
	}

	return space
}

// Subnamespace joins name using the parent's separator, then applies child
// literals. A child's Separator changes only its future children, never this
// join. TTL and errors are inherited. An empty child is invalid, not a
// singleton key.
//
//	base := cache.NewNamespace[string]("app")
//	child := base.Subnamespace("users", {
//		Separator: "/",
//	})
//	_ = child.Key("42") // app:users/42
func (space Namespace[T]) Subnamespace(name string, layers ...NamespaceOptions) Namespace[T] {
	child := space

	child.policy.err = space.Err()

	if name == "" && child.policy.err == nil {
		child.policy.err = ErrInvalidKey
	}

	child.name = space.name + space.separator + name

	return child.Derive(layers...)
}

// Key joins a nonempty literal child using this namespace's separator, inheriting
// TTL and sticky errors. Use NewKey for standalone or empty identities.
//
//	space := cache.NewNamespace[string]("users")
//	_ = space.Key("42") // users:42
func (space Namespace[T]) Key(name string, layers ...KeyOptions) Key[T] {
	key := Key[T]{name: space.name + space.separator + name, policy: space.policy, valid: true}

	key.policy.err = space.Err()

	if name == "" && key.policy.err == nil {
		key.policy.err = ErrInvalidKey
	}

	return key.Derive(layers...)
}

// Derive copies this key and applies write-policy literals. Identity is
// unchanged; inherited errors remain sticky, a zero Key cannot become valid
// through edits, and a zero TTL field keeps the inherited lifetime.
//
//	base := cache.NewKey[string]("version")
//	local := base.Derive({
//		TTL: time.Minute,
//	})
//	_ = local.Name() // version
func (key Key[T]) Derive(layers ...KeyOptions) Key[T] {
	key.policy.err = key.Err()
	key.policy.apply(options.Merge(layers).TTL)

	return key
}

// Name explicitly reveals the exact prefix, without validation or normalization.
// Avoid logging it: names may contain personal identifiers or secrets.
//
//	name := cache.NewNamespace[string]("users").Name() // users
//	_ = name
func (space Namespace[T]) Name() string { return space.name }

// Separator returns the literal join string used for future children, including
// an explicit empty string. It does not describe separators already in Name.
//
//	separator := cache.NewNamespace[string]("users").Separator() // :
//	_ = separator
func (space Namespace[T]) Separator() string { return space.separator }

// TTL returns the inherited write lifetime, not a stored entry's remaining time.
// Zero means no expiry. Inspect Err before using an invalid definition.
//
//	lifetime := cache.NewNamespace[string]("users").TTL() // 0
//	_ = lifetime
func (space Namespace[T]) TTL() time.Duration { return space.policy.ttl }

// Err returns the first declaration failure, or nil for a valid namespace.
// Empty and zero namespaces wrap ErrInvalidKey; errors never contain names.
//
//	if err := cache.NewNamespace[string]("").Err(); err != nil {
//		_ = errors.Is(err, cache.ErrInvalidKey)
//	}
func (space Namespace[T]) Err() error {
	if space.policy.err != nil {
		return space.policy.err
	}

	if space.name == "" {
		return ErrInvalidKey
	}

	return nil
}

// Name explicitly reveals the exact driver identity, even for invalid keys.
// Do not log it indiscriminately: ordinary formatting intentionally redacts it.
//
//	name := cache.NewKey[string]("version").Name() // version
//	_ = name
func (key Key[T]) Name() string { return key.name }

// TTL returns the write lifetime; zero means no expiry. This is not the stored
// entry's remaining lifetime, which is available from Cache.TTL.
//
//	lifetime := cache.NewKey[string]("version").TTL() // 0
//	_ = lifetime
func (key Key[T]) TTL() time.Duration { return key.policy.ttl }

// Err returns the first declaration error or nil. A zero Key is invalid, unlike
// NewKey with an explicit empty name. Returned errors contain no identities.
//
//	key := cache.NewKey[string]("")
//	if err := key.Err(); err != nil {
//		return err
//	}
func (key Key[T]) Err() error {
	if key.policy.err != nil {
		return key.policy.err
	}

	if !key.valid {
		return ErrInvalidKey
	}

	return nil
}

// String redacts identity for ordinary formatting; use Name for explicit access.
//
//	text := cache.NewKey[string]("secret").String() // cache.Key[redacted]
//	_ = text
func (key Key[T]) String() string { return "cache.Key[redacted]" }

// GoString redacts identity even in Go-syntax diagnostic formatting.
//
//	text := cache.NewKey[string]("secret").GoString()
//	_ = text // cache.Key[redacted]
func (key Key[T]) GoString() string { return key.String() }

// LogValue redacts the complete key for structured loggers, not just its name.
//
//	value := cache.NewKey[string]("secret").LogValue()
//	_ = value.String() // cache.Key[redacted]
func (key Key[T]) LogValue() slog.Value { return slog.StringValue(key.String()) }

// Format prevents any format verb from reflecting a key's private identity,
// including mismatched verbs such as %d. String quoting and hexadecimal verbs
// apply to the redacted marker; other verbs render that marker as a string.
// Width and precision never apply to the actual key name. Use Name explicitly
// when the physical identity is required.
//
// Example:
//
//	key := cache.NewKey[string]("private-key")
//	text := fmt.Sprintf("%d", key) // cache.Key[redacted]
//	_ = text
func (key Key[T]) Format(state fmt.State, verb rune) {
	formatDefinition(state, verb, key.String())
}

// String redacts the namespace identity in ordinary diagnostic formatting.
//
//	text := cache.NewNamespace[string]("secret").String()
//	_ = text // cache.Namespace[redacted]
func (space Namespace[T]) String() string { return "cache.Namespace[redacted]" }

// GoString redacts the namespace identity in Go-syntax diagnostic formatting.
//
//	text := cache.NewNamespace[string]("secret").GoString()
//	_ = text // cache.Namespace[redacted]
func (space Namespace[T]) GoString() string { return space.String() }

// LogValue redacts the complete definition when a structured logger inspects it.
//
//	value := cache.NewNamespace[string]("secret").LogValue()
//	_ = value.String() // cache.Namespace[redacted]
func (space Namespace[T]) LogValue() slog.Value { return slog.StringValue(space.String()) }

// Format prevents diagnostic formatting from reflecting a namespace's private
// prefix. Quoting and hexadecimal verbs format only its redacted marker; all
// other verbs render that marker as a string. Explicit Name access remains the
// intentional escape hatch, independently of formatting flags or precision.
//
// Example:
//
//	space := cache.NewNamespace[string]("private-prefix")
//	text := fmt.Sprintf("%d", space) // cache.Namespace[redacted]
//	_ = text
func (space Namespace[T]) Format(state fmt.State, verb rune) {
	formatDefinition(state, verb, space.String())
}

// formatDefinition applies formatting only to a redacted definition marker.
// String-like verbs retain their ordinary quoting/encoding; unsupported verbs
// normalize to string formatting so fmt never falls back to reflecting fields.
// Both Key and Namespace must use this same policy to prevent identity leaks.
func formatDefinition(state fmt.State, verb rune, marker string) {
	switch verb {
	case 'q', 'x', 'X':
	default:
		verb = 's'
	}

	// Formatter has no error result; fmt owns the enclosing output operation.
	_, _ = fmt.Fprintf(state, fmt.FormatString(state, verb), marker)
}

// validateKey gives cancellation precedence over declaration errors. Facades
// call it before encoding, decoding, computing, or performing driver I/O.
func validateKey[T any](ctx context.Context, key Key[T]) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	return key.Err()
}
