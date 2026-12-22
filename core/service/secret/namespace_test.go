package secret_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"arkoren.dev/core/service/secret"
	"arkoren.dev/core/service/secret/memorysecret"
)

// ExampleNewNamespace shows exact-name composition with a separator selected
// for the provider. A child option changes future joins, not its own prefix.
func ExampleNewNamespace() {
	credentials := secret.NewNamespace("production", "/")
	database := credentials.Subnamespace("database", {
		Separator: "-",
	})

	definition := database.Secret[map[string]string]("credentials")

	if err := definition.Err(); err != nil {
		fmt.Println(err)

		return
	}

	store := secret.New(memorysecret.New({
		Values: map[string][]byte{
			"production/database-credentials": []byte(`{"password":"example"}`),
		},
	}))

	value, err := store.Get(context.Background(), definition)

	if err != nil {
		fmt.Println(err)

		return
	}

	fmt.Println(definition.Name(), value["password"] != "")
	// Output: production/database-credentials true
}

// TestNamespaceLiteralNames verifies that joins retain spaces, punctuation,
// and delimiters already present in both parent and child names.
func TestNamespaceLiteralNames(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace(" prod/ ", "/")
	leaf := credentials.Subnamespace("/database ").Secret[int](" /password")

	if leaf.Name() != " prod/ //database / /password" || leaf.Err() != nil {
		t.Fatalf("literal name = %q, error = %v", leaf.Name(), leaf.Err())
	}
}

// TestNamespaceExplicitEmptySeparator checks that empty is concatenation,
// including after no-op derivation, rather than selecting a hidden default.
func TestNamespaceExplicitEmptySeparator(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("prod", "").Derive().Subnamespace("Database")

	if credentials.Separator() != "" || credentials.Secret[int]("Password").Name() != "prodDatabasePassword" {
		t.Fatal("empty separator was not preserved")
	}
}

// TestNamespaceMultibyteSeparator checks delimiters are literal strings,
// not restricted to ASCII or truncated to a single rune.
func TestNamespaceMultibyteSeparator(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("prod", "🗝::")

	if credentials.Secret[int]("password").Name() != "prod🗝::password" {
		t.Fatal("multibyte separator changed")
	}
}

// TestNamespaceChildOverridesOnlyFutureJoins checks parent composition takes
// place before child options and no-op derivation preserves the child policy.
func TestNamespaceChildOverridesOnlyFutureJoins(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("prod", ":")

	database := credentials.Subnamespace("database", {
		Separator: "-",
	}).Derive()

	if database.Name() != "prod:database" || database.Secret[int]("password").Name() != "prod:database-password" {
		t.Fatal("child override rewrote its prefix or was lost")
	}

	if credentials.Secret[int]("password").Name() != "prod:password" {
		t.Fatal("child override mutated parent")
	}
}

// TestNamespaceDisableSeparatorConcatenates checks that DisableSeparator
// switches a derived namespace to concatenation and takes precedence over
// Separator, while an empty Separator keeps the inherited delimiter.
func TestNamespaceDisableSeparatorConcatenates(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("prod", "/")
	flat := credentials.Derive({
		Separator:        "-",
		DisableSeparator: true,
	})
	child := credentials.Subnamespace("Database", {
		DisableSeparator: true,
	})
	inherited := credentials.Derive({})

	if flat.Secret[int]("Token").Name() != "prodToken" || flat.Separator() != "" {
		t.Fatal("DisableSeparator did not concatenate")
	}

	if child.Name() != "prod/Database" || child.Secret[int]("Token").Name() != "prod/DatabaseToken" {
		t.Fatal("child option rewrote its prefix or was not applied to future joins")
	}

	if inherited.Separator() != "/" || credentials.Separator() != "/" {
		t.Fatal("empty options changed the inherited separator")
	}
}

// TestNamespaceOptionsApplyOnInvalid checks later literals win and that options
// cannot repair an invalid declaration.
func TestNamespaceOptionsApplyOnInvalid(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("", "/")
	credentials = credentials.Derive({
		Separator: ":",
	}, {
		Separator: "-",
	}).Subnamespace("child", {
		Separator: "+",
	})

	if credentials.Separator() != "+" || !errors.Is(credentials.Err(), secret.ErrInvalidSecret) {
		t.Fatal("invalid declaration was repaired or final option lost")
	}
}

// TestNamespaceInvalidAncestorsStayInvalid checks failed parent and child
// declarations cannot become valid simply by composing a nonempty leaf name.
func TestNamespaceInvalidAncestorsStayInvalid(t *testing.T) {
	t.Parallel()

	valid := secret.NewNamespace("private-prefix", "/")

	for _, credentials := range []secret.Namespace{
		{},
		secret.NewNamespace("", "/"),
		valid.Subnamespace(""),
		valid.Subnamespace("").Derive(),
		(secret.Namespace{}).Subnamespace("child"),
	} {
		if !errors.Is(credentials.Err(), secret.ErrInvalidSecret) {
			t.Fatal("invalid namespace accepted")
		}

		leaf := credentials.Derive().Subnamespace("nested").Secret[int]("password")

		if _, err := secret.New(nil).Get(t.Context(), leaf); !errors.Is(err, secret.ErrInvalidSecret) {
			t.Fatalf("invalid leaf Get = %v", err)
		}
	}
}

// TestNamespaceEmptyLeafIsInvalid checks a nonempty composed prefix cannot
// hide an empty leaf, and validation errors disclose neither prefix nor type.
func TestNamespaceEmptyLeafIsInvalid(t *testing.T) {
	t.Parallel()

	leaf := secret.NewNamespace("private-prefix", "/").Secret[int]("")

	if !errors.Is(leaf.Err(), secret.ErrInvalidSecret) {
		t.Fatal("empty leaf accepted")
	}

	if _, err := secret.New(nil).Get(t.Context(), leaf); !errors.Is(err, secret.ErrInvalidSecret) {
		t.Fatalf("empty leaf Get = %v", err)
	}

	if strings.Contains(leaf.Err().Error(), "private") || strings.Contains(leaf.Err().Error(), "int") {
		t.Fatal("declaration error disclosed identity or type")
	}
}

// TestNamespaceCancellationPrecedesValidation checks invalid namespace leaves
// retain the typed reader's cancellation precedence without provider access.
func TestNamespaceCancellationPrecedesValidation(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	leaf := (secret.Namespace{}).Secret[int]("password")

	if _, err := secret.New(nil).Get(ctx, leaf); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get error = %v", err)
	}
}

// TestNamespaceReadsCurrentAndPreservesPinnedAccess checks exact provider
// identity, typed JSON reads after rotation, and unchanged raw version access.
func TestNamespaceReadsCurrentAndPreservesPinnedAccess(t *testing.T) {
	t.Parallel()

	store := secret.New(memorysecret.New())
	leaf := secret.NewNamespace(" prod/", "/").Secret[map[string]string]("database ")

	first, err := store.Put(t.Context(), " prod//database ", []byte(`{"password":"old"}`))

	if err != nil {
		t.Fatal(err)
	}

	before, err := store.Get(t.Context(), leaf)

	if err != nil || before["password"] != "old" {
		t.Fatalf("initial = %v, error = %v", before, err)
	}

	if _, err := store.Update(t.Context(), " prod//database ", []byte(`{"password":"new"}`)); err != nil {
		t.Fatal(err)
	}

	after, err := store.Get(t.Context(), leaf)

	if err != nil || after["password"] != "new" {
		t.Fatalf("rotated = %v, error = %v", after, err)
	}

	pinned, err := store.Driver().Get(t.Context(), secret.Reference{Name: leaf.Name(), Version: first.Version})

	if err != nil || string(pinned.Data) != `{"password":"old"}` {
		t.Fatalf("pinned = %s, error = %v", pinned.Data, err)
	}
}

// TestNamespaceFormattingRedactsIdentity checks ordinary, detailed, quoted,
// hexadecimal, and structured diagnostics while preserving explicit Name access.
func TestNamespaceFormattingRedactsIdentity(t *testing.T) {
	t.Parallel()

	credentials := secret.NewNamespace("private-prefix", "private-separator")
	text := fmt.Sprintf("%v %+v %#v %s %q %x", credentials, credentials, credentials, credentials, credentials, credentials)

	if strings.Contains(text, "private") || strings.Contains(slog.AnyValue(credentials).Resolve().String(), "private") {
		t.Fatal("namespace formatting leaked identity")
	}

	if fmt.Sprint(credentials) != "secret.Namespace([redacted])" {
		t.Fatal("unexpected namespace format label")
	}

	if slog.AnyValue(credentials).Resolve().String() != "secret.Namespace([redacted])" {
		t.Fatal("unexpected structured namespace label")
	}

	if credentials.Name() != "private-prefix" {
		t.Fatal("explicit name access changed")
	}
}
