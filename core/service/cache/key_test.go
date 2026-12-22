package cache_test

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/cache"
)

// TestNamespaceDefaults verifies literal colon joins and no-expiry policy.
func TestNamespaceDefaults(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string]("users")
	key := space.Key("42")

	if space.Name() != "users" || space.Separator() != ":" || space.TTL() != 0 {
		t.Fatal("unexpected namespace defaults")
	}

	if key.Name() != "users:42" || key.TTL() != 0 || key.Err() != nil {
		t.Fatal("unexpected key defaults")
	}
}

// TestNamespaceExplicitDotPreservesLegacyNames verifies opting into the former
// separator preserves literal dots across derivation and nested namespaces.
func TestNamespaceExplicitDotPreservesLegacyNames(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string]("app.v1", {
		Separator: ".",
	})

	key := space.Derive().Subnamespace("users").Key("42")

	if key.Name() != "app.v1.users.42" || key.Err() != nil {
		t.Fatalf("explicit dot identity = %q, %v", key.Name(), key.Err())
	}
}

// TestNamespaceLiteralBytes verifies joins preserve separators, whitespace,
// delimiters, Unicode, and arbitrary bytes rather than encoding components.
func TestNamespaceLiteralBytes(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string](" \x00é.")
	key := space.Subnamespace(".child ").Key(".leaf:\xff")

	if key.Name() != " \x00é.:.child :.leaf:\xff" {
		t.Fatalf("literal identity = %q", key.Name())
	}
}

// TestSubnamespaceUsesParentSeparator verifies child edits affect subsequent joins
// only, and lifetime inheritance can be overridden independently at each level.
func TestSubnamespaceUsesParentSeparator(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[int]("app", {
		Separator: ":",
		TTL:       time.Hour,
	})

	child := space.Subnamespace("users", {
		Separator: "/",
		TTL:       time.Minute,
	})

	key := child.Key("42")

	if child.Name() != "app:users" || key.Name() != "app:users/42" || key.TTL() != time.Minute {
		t.Fatal("child did not inherit the join and override the policy")
	}

	if space.Key("42").TTL() != time.Hour || space.Separator() != ":" {
		t.Fatal("parent was changed")
	}
}

// TestDisableSeparatorConcatenates verifies that DisableSeparator joins names
// by plain concatenation and that derivation and inheritance keep the choice.
func TestDisableSeparatorConcatenates(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string]("app", {
		DisableSeparator: true,
	})

	key := space.Derive().Subnamespace("users").Key("42")

	if key.Name() != "appusers42" || space.Separator() != "" {
		t.Fatalf("identity = %q", key.Name())
	}
}

// TestNamespaceDeriveKeepsParentAndInheritedValues verifies that Derive leaves
// the parent unchanged and that unset fields keep the inherited TTL.
func TestNamespaceDeriveKeepsParentAndInheritedValues(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string]("app", {
		TTL: time.Hour,
	})

	local := space.Derive({
		Separator: "/",
	})

	if space.TTL() != time.Hour || space.Err() != nil || space.Separator() != ":" {
		t.Fatal("derivation changed parent")
	}

	if local.TTL() != time.Hour || local.Key("42").Name() != "app/42" {
		t.Fatal("derived policy or identity changed")
	}
}

// TestKeyDeriveKeepsIdentityAndParent verifies that a derived write lifetime
// does not change identity or the original key, and that a zero TTL keeps the
// inherited lifetime.
func TestKeyDeriveKeepsIdentityAndParent(t *testing.T) {
	t.Parallel()

	key := cache.NewKey[string]("app/42", {
		TTL: time.Minute,
	})

	same := key.Derive({})
	longer := key.Derive({
		TTL: time.Hour,
	})

	if key.Name() != "app/42" || key.TTL() != time.Minute || key.Err() != nil {
		t.Fatal("original key changed")
	}

	if same.TTL() != time.Minute || longer.Name() != key.Name() || longer.TTL() != time.Hour || longer.Err() != nil {
		t.Fatal("derived key changed identity or lifetime")
	}
}

// TestNewKeyPreservesExactNames verifies standalone keys accept explicit empty
// strings, unlike invalid zero keys and empty namespace children.
func TestNewKeyPreservesExactNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", " ", "a.b:c/", "\x00\xff"} {
		key := cache.NewKey[int](name)

		if key.Name() != name || key.Err() != nil {
			t.Fatalf("standalone key %q rejected or modified", name)
		}
	}

	var zero cache.Key[int]

	if !errors.Is(zero.Err(), cache.ErrInvalidKey) || !errors.Is(zero.Derive().Err(), cache.ErrInvalidKey) {
		t.Fatal("zero key became valid")
	}

	if !errors.Is(cache.NewNamespace[int]("app").Key("").Err(), cache.ErrInvalidKey) {
		t.Fatal("empty child accepted")
	}
}

// TestInvalidNamespaceErrorsPropagate verifies an invalid root cannot become
// valid through subnamespaces, keys, derivation, or later successful settings.
func TestInvalidNamespaceErrorsPropagate(t *testing.T) {
	t.Parallel()

	var zero cache.Namespace[int]
	space := zero.Subnamespace("child").Derive({
		TTL: time.Minute,
	})

	if !errors.Is(space.Err(), cache.ErrInvalidKey) || !errors.Is(space.Key("id").Err(), cache.ErrInvalidKey) {
		t.Fatal("zero namespace error lost")
	}

	if !errors.Is(cache.NewNamespace[int]("").Err(), cache.ErrInvalidKey) {
		t.Fatal("empty root accepted")
	}

	if !errors.Is(cache.NewNamespace[int]("app").Subnamespace("").Err(), cache.ErrInvalidKey) {
		t.Fatal("empty subnamespace accepted")
	}
}

// TestNegativeTTLIsSticky verifies negative policy fails without leaking names,
// even when derivation later provides a valid lifetime.
func TestNegativeTTLIsSticky(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[int]("secret", {
		TTL: -time.Second,
	}).Derive({
		TTL: time.Minute,
	})

	key := space.Subnamespace("private").Key("identifier", {
		TTL: time.Hour,
	})

	if !errors.Is(key.Err(), cache.ErrInvalidTTL) || strings.Contains(key.Err().Error(), "secret") {
		t.Fatal("inherited error lost or identity exposed")
	}

	standalone := cache.NewKey[int]("secret", {
		TTL: -time.Second,
	}).Derive({
		TTL: time.Minute,
	})

	if !errors.Is(standalone.Err(), cache.ErrInvalidTTL) {
		t.Fatal("standalone key error lost")
	}
}

// TestLaterLiteralReplacesNegativeTTL verifies that literals given to one
// constructor merge before validation, so a later valid TTL replaces an earlier
// invalid one.
func TestLaterLiteralReplacesNegativeTTL(t *testing.T) {
	t.Parallel()

	key := cache.NewKey[int]("key", {
		TTL: -time.Second,
	}, {
		TTL: time.Minute,
	})

	if key.Err() != nil || key.TTL() != time.Minute {
		t.Fatalf("ttl = %v, err = %v", key.TTL(), key.Err())
	}
}

// TestDefinitionFormattingRedactsNames checks ordinary and Go-syntax formatting
// and structured-log values never reveal identity, while Name remains explicit.
func TestDefinitionFormattingRedactsNames(t *testing.T) {
	t.Parallel()

	space := cache.NewNamespace[string]("secret-identity")
	key := space.Key("private")

	for _, text := range []string{
		fmt.Sprintf("%v %+v %#v %s %q", key, key, key, key, key),
		fmt.Sprintf("%v %+v %#v %s %q", space, space, space, space, space),
		key.LogValue().String(), space.LogValue().String(),
	} {
		if strings.Contains(text, "secret") || strings.Contains(text, "private") {
			t.Fatalf("identity exposed: %s", text)
		}
	}

	if key.Name() != "secret-identity:private" {
		t.Fatal("explicit name unavailable")
	}
}

// TestGenericKeyRetypingRejected compiles negative fixtures against the current
// public API. Both assignment and explicit conversion must reject changing T.
func TestGenericKeyRetypingRejected(t *testing.T) {
	t.Parallel()

	command := exec.CommandContext(t.Context(), "go", "test", "-gcflags=-e", "./testdata/retyping")

	output, err := command.CombinedOutput()

	if err == nil {
		t.Fatal("cross-instantiation retyping compiled")
	}

	for _, diagnostic := range []string{
		"cannot convert cache.NewKey[string]",
		"cannot convert cache.NewNamespace[string]",
		"cannot use cache.NewKey[string]",
		"cannot use 42",
		"argument to store.Get[int]",
		"argument to store.Put[int]",
		"argument to store.Increment",
		"argument to store.Decrement",
		"argument to store.IncrementWithTTL",
		"in call to store.Has, cannot infer T",
		"in call to store.Delete, cannot infer T",
		"in call to store.TTL, cannot infer T",
	} {
		if !strings.Contains(string(output), diagnostic) {
			t.Fatalf("missing %q diagnostic: %s", diagnostic, output)
		}
	}
}

// TestDeriveDoesNotChangeOriginals verifies that derived namespaces and keys
// leave the definitions they came from unchanged.
func TestDeriveDoesNotChangeOriginals(t *testing.T) {
	t.Parallel()

	base := cache.NewNamespace[string]("app")
	derived := base.Derive({
		Separator: ".",
		TTL:       time.Minute,
	})
	key := derived.Key("id").Derive({
		TTL: time.Hour,
	})

	if derived.Separator() != "." || derived.TTL() != time.Minute || derived.Err() != nil {
		t.Fatal("derived namespace changed")
	}

	if key.Name() != "app.id" || key.TTL() != time.Hour || key.Err() != nil {
		t.Fatal("derived key changed")
	}

	if base.Separator() != ":" || base.TTL() != 0 {
		t.Fatal("derivation changed parent")
	}
}

// TestStateCacheFormattingRejectsReflectiveVerbLeaks covers format mismatches
// as well as ordinary string verbs: diagnostics must not fall back to reflecting
// a definition's private name when the caller accidentally chooses a bad verb.
func TestStateCacheFormattingRejectsReflectiveVerbLeaks(t *testing.T) {
	t.Parallel()

	for _, definition := range []any{
		cache.NewKey[string]("private-cache-identity"),
		cache.NewNamespace[string]("private-cache-identity"),
	} {
		text := fmt.Sprintf("%d %f %t %v %#v %s %q", definition, definition, definition,
			definition, definition, definition, definition)

		if strings.Contains(text, "private-cache-identity") {
			t.Fatalf("formatting exposed a cache identity: %s", text)
		}
	}
}
