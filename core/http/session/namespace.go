package session

import (
	"fmt"
	"log/slog"

	"arkoren.dev/core/options"
)

// Namespace is an immutable literal prefix for fields of T. It composes JSON
// member names, not cache record names: [Options.Namespace] selects cache records
// separately. Namespaces do not isolate storage, register schemas, or own TTL;
// session middleware owns lifetime. The zero value is invalid.
//
// Example:
//
//	preferences := session.NewNamespace[string]("preferences")
//	theme := preferences.Field("theme") // preferences:theme
//	if err := current.Put(theme, "dark"); err != nil {
//		return err
//	}
type Namespace[T any] struct {
	// name is the exact published prefix, without escaping or normalization.
	name string

	// separator joins future children without rewriting existing name bytes.
	separator string

	// err preserves invalid ancestors even after a nonempty name is composed.
	err error

	// _ prevents assignment and conversion between different T instantiations.
	_ [0]*T
}

// NamespaceOptions configures [NewNamespace], [Namespace.Derive] and
// [Namespace.Subnamespace]. Both fields only change how future children are
// joined: the existing name never changes. Several literals merge as described
// for [options.Merge].
//
// Example:
//
//	preferences := session.NewNamespace[string]("preferences", {
//		Separator: "/",
//	})
//	_ = preferences.Field("theme") // preferences/theme
type NamespaceOptions struct {
	// Separator is the literal string that joins the next child to the name.
	// Empty keeps the inherited separator, which is ":" for a new namespace.
	// No trimming, escaping, or normalization occurs.
	Separator string

	// DisableSeparator joins future children by plain concatenation instead of
	// with a separator, and is inherited by derived namespaces. It takes
	// precedence over Separator. Use it when the prefix already ends in its own
	// delimiter, such as "preferences:".
	DisableSeparator bool
}

// NewNamespace declares a nonempty literal prefix with default separator ":".
// Empty prefixes retain [ErrInvalidField], including in descendants. The
// options cannot repair invalid prefixes. Prefer [NewField] when the exact
// standalone member name is already known.
//
// Example:
//
//	preferences := session.NewNamespace[string]("preferences")
//	if err := preferences.Err(); err != nil {
//		return err
//	}
//	_ = preferences.Field("theme")
func NewNamespace[T any](prefix string, layers ...NamespaceOptions) Namespace[T] {
	return (Namespace[T]{name: prefix, separator: ":"}).Derive(layers...)
}

// Name returns the exact composed prefix, including invalid declarations.
// Formatting redacts this identity; use Name only for deliberate inspection.
//
// Example:
//
//	name := session.NewNamespace[int]("cart").Name() // "cart"
//	_ = name
func (space Namespace[T]) Name() string {
	return space.name
}

// Separator returns the literal join string for future fields and namespaces.
// An empty result means concatenation; Derive does not reapply the default.
//
// Example:
//
//	separator := session.NewNamespace[int]("cart").Separator() // ":"
//	_ = separator
func (space Namespace[T]) Separator() string {
	return space.separator
}

// Err returns [ErrInvalidField] for zero, empty, or invalid descendant
// declarations. Errors never disclose names or types. A nonempty Name alone
// does not establish validity: an invalid ancestor remains invalid.
//
// Example:
//
//	if err := session.NewNamespace[int]("cart").Err(); err != nil {
//		return err
//	}
func (space Namespace[T]) Err() error {
	if space.err != nil {
		return space.err
	}

	if space.name == "" {
		return ErrInvalidField
	}

	return nil
}

// Derive publishes an independent namespace after applying the options. It
// preserves the prefix, inherited errors, and separator without reapplying
// defaults; zero option fields keep the inherited separator.
//
// Example:
//
//	base := session.NewNamespace[string]("preferences")
//	local := base.Derive({
//		Separator: "/",
//	})
//	_ = local.Field("theme") // preferences/theme
func (space Namespace[T]) Derive(layers ...NamespaceOptions) Namespace[T] {
	settings := options.Merge(layers)

	space.err = space.Err()

	if settings.DisableSeparator {
		space.separator = ""
	} else if settings.Separator != "" {
		space.separator = settings.Separator
	}

	return space
}

// Subnamespace joins a literal child using the parent's separator before
// applying child options. A child separator affects only future joins. Empty
// children and invalid ancestors retain [ErrInvalidField] through later edits.
//
// Example:
//
//	base := session.NewNamespace[string]("preferences")
//	child := base.Subnamespace("display", {
//		Separator: "/",
//	})
//	_ = child.Field("theme") // preferences:display/theme
func (space Namespace[T]) Subnamespace(name string, layers ...NamespaceOptions) Namespace[T] {
	child := space

	child.err = space.Err()

	if name == "" {
		child.err = ErrInvalidField
	}

	child.name = space.name + space.separator + name

	return child.Derive(layers...)
}

// Format redacts namespace identities for every fmt verb, including detailed Go
// formatting. Use [Namespace.Name] explicitly when the identity is needed.
//
// Example:
//
//	text := fmt.Sprintf("%+v", session.NewNamespace[int]("cart"))
//	_ = text // "session.Namespace([redacted])"
func (space Namespace[T]) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte("session.Namespace([redacted])")) // fmt owns write errors.
}

// LogValue redacts namespace identities in structured logs independently of
// fmt formatting. It does not expose the prefix, separator, or value type.
//
// Example:
//
//	logger.Info("session fields", "namespace", session.NewNamespace[int]("cart"))
func (space Namespace[T]) LogValue() slog.Value {
	return slog.StringValue("session.Namespace([redacted])")
}
