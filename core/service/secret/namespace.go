package secret

import (
	"fmt"
	"log/slog"

	"arkoren.dev/core/options"
)

// Namespace composes literal references for related Secret definitions. The
// prefix normally carries the scheme, as in "aws:tenants", so every leaf is a
// complete static reference such as "aws:tenants/acme". The namespace is not
// tied to a decoding type: each [Namespace.Secret] call chooses its own. It is
// immutable and does not register schemas, cache values, pin versions, isolate
// a provider, or provide bulk operations. Its zero value is invalid. Name
// explicitly exposes the otherwise redacted prefix; provider-specific naming
// restrictions remain the driver's concern.
//
// Example:
//
//	credentials := secret.NewNamespace("vault:production", "/")
//	database := credentials.Secret[map[string]string]("database")
//	config, err := secrets.Get(ctx, database)
//	if err != nil {
//		return err
//	}
//	useCredential(config["password"])
type Namespace struct {
	// name is the literal prefix used for future child and leaf names.
	name string

	// separator joins this prefix to each immediate child without escaping.
	separator string

	// err preserves the first declaration failure through descendants.
	err error
}

// NamespaceOptions changes how a derived namespace joins future names. It
// applies to [Namespace.Derive] and [Namespace.Subnamespace]; [NewNamespace]
// takes its separator positionally. When several literals are given, each
// non-zero field of a later one replaces the earlier value.
//
// Example:
//
//	credentials := secret.NewNamespace("production", "/")
//	flat := credentials.Derive({
//		Separator: "-",
//	})
//	_ = flat.Secret[string]("token").Name() // "production-token"
type NamespaceOptions struct {
	// Separator replaces the delimiter inherited from the parent for future
	// joins. Empty keeps the inherited delimiter; use DisableSeparator to join
	// by direct concatenation. Any other string is valid, including multibyte
	// strings, and is neither trimmed nor escaped.
	Separator string

	// DisableSeparator joins future names by direct concatenation, with no
	// delimiter. It takes precedence over Separator. Without it the parent's
	// delimiter is inherited, unlike an empty positional separator in
	// [NewNamespace], which already means concatenation.
	DisableSeparator bool
}

// NewNamespace declares a literal prefix and its required separator without
// I/O. There is intentionally no default delimiter because providers accept
// different naming syntax. Empty separator means direct concatenation; empty
// prefix is ErrInvalidSecret. Neither names nor separators are normalized.
//
// Example:
//
//	credentials := secret.NewNamespace("production", "/")
//	if err := credentials.Err(); err != nil {
//		return err
//	}
//	_ = credentials.Secret[string]("token")
func NewNamespace(prefix string, separator string) Namespace {
	return publishNamespace(prefix, separator, nil, nil)
}

// publishNamespace validates the prefix and applies the separator overrides of
// layers to the inherited separator. An inherited error takes precedence; a
// missing prefix or a failed ancestor cannot be repaired by options.
func publishNamespace(name, separator string, err error, layers []NamespaceOptions) Namespace {
	if err == nil && name == "" {
		err = ErrInvalidSecret
	}

	settings := options.Merge(layers)

	if settings.DisableSeparator {
		separator = ""
	} else if settings.Separator != "" {
		separator = settings.Separator
	}

	return Namespace{name: name, separator: separator, err: err}
}

// Name returns the literal composed prefix, even for invalid declarations.
// This is an intentional escape hatch from diagnostic and slog redaction;
// check Err before using it as a provider identity.
//
// Example:
//
//	prefix := secret.NewNamespace("production", "/").Name()
//	_ = prefix // "production"
func (namespace Namespace) Name() string {
	return namespace.name
}

// Separator returns the exact delimiter used for future names. An empty
// delimiter means concatenation, not a default; no trimming or escaping occurs.
//
// Example:
//
//	delimiter := secret.NewNamespace("production", "/").Separator()
//	_ = delimiter // "/"
func (namespace Namespace) Separator() string {
	return namespace.separator
}

// Err reports the first inherited declaration failure, or ErrInvalidSecret
// for an empty prefix or zero namespace. Errors contain no names or types.
// Descendants retain this failure even when their composed names are nonempty.
//
// Example:
//
//	if err := secret.NewNamespace("", "/").Err(); err != nil {
//		return err
//	}
func (namespace Namespace) Err() error {
	if namespace.err != nil {
		return namespace.err
	}

	if namespace.name == "" {
		return ErrInvalidSecret
	}

	return nil
}

// Derive publishes an independent namespace with the same prefix, delimiter,
// and first error, then applies layers to the delimiter. It never mutates its
// source.
//
// Example:
//
//	credentials := secret.NewNamespace("production", "/")
//	flat := credentials.Derive({
//		Separator: "-",
//	})
//	_ = flat.Secret[string]("token").Name() // "production-token"
func (namespace Namespace) Derive(layers ...NamespaceOptions) Namespace {
	return publishNamespace(namespace.name, namespace.separator, namespace.Err(), layers)
}

// Subnamespace joins name with the parent's delimiter before applying layers,
// which affect only future joins. Empty child names are invalid; the parent's
// error wins over a child error.
//
// Example:
//
//	credentials := secret.NewNamespace("production", "/")
//	database := credentials.Subnamespace("database", {
//		Separator: "-",
//	})
//	_ = database.Secret[string]("password").Name() // "production/database-password"
func (namespace Namespace) Subnamespace(name string, layers ...NamespaceOptions) Namespace {
	err := namespace.Err()

	if err == nil && name == "" {
		err = ErrInvalidSecret
	}

	return publishNamespace(namespace.name+namespace.separator+name, namespace.separator, err, layers)
}

// Secret declares a static definition of type T for the literal joined
// reference (see [NewSecret]). T is a type argument of this generic method, so
// one namespace serves secrets of different types. Empty leaf names and invalid
// ancestors produce ErrInvalidSecret definitions that Get rejects before
// provider I/O. Reads still select the current version; this operation neither
// loads nor registers a secret.
//
// Example:
//
//	credentials := secret.NewNamespace("production", "/")
//	token, err := secrets.Get(ctx, credentials.Secret[string]("token"))
//	if err != nil {
//		return err
//	}
//	useCredential(token)
func (namespace Namespace) Secret[T any](name string) Secret[T] {
	err := namespace.Err()

	if err == nil && name == "" {
		err = ErrInvalidSecret
	}

	return Secret[T]{name: namespace.name + namespace.separator + name, err: err}
}

// Format redacts the prefix for every fmt verb, including Go-syntax output.
// Use Name explicitly when a provider identity is required.
//
// Example:
//
//	text := fmt.Sprintf("%#v", secret.NewNamespace("production", "/"))
//	_ = text // "secret.Namespace([redacted])"
func (namespace Namespace) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte("secret.Namespace([redacted])")) // fmt owns write errors.
}

// LogValue redacts the prefix in structured logs independently of fmt.
// Explicit Name access and decoded secret values are not sanitized.
//
// Example:
//
//	logger.Info("secret namespace", "namespace", secret.NewNamespace("production", "/"))
func (namespace Namespace) LogValue() slog.Value {
	return slog.StringValue("secret.Namespace([redacted])")
}
