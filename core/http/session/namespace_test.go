package session_test

import (
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"testing"

	"arkoren.dev/core/http/session"
)

// TestNamespaceDefaultLiteralJoin verifies opaque bytes and the default colon
// without allowing normalization of spaces, embedded delimiters, or slashes.
func TestNamespaceDefaultLiteralJoin(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[int](" tenant:/ ")
	field := space.Field(" /user: ")

	if space.Name() != " tenant:/ " || space.Separator() != ":" || space.Err() != nil {
		t.Fatalf("namespace = %q, %q, %v", space.Name(), space.Separator(), space.Err())
	}

	if field.Name() != " tenant:/ : /user: " || field.Err() != nil {
		t.Fatalf("field = %q, %v", field.Name(), field.Err())
	}
}

// TestNamespaceMultibyteSeparator verifies separators are literal strings,
// rather than single-byte delimiters, and child overrides happen after joining.
func TestNamespaceMultibyteSeparator(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[string]("設定", {
		Separator: " → ",
	})

	child := space.Subnamespace("表示", {
		Separator: "::",
	})

	if child.Name() != "設定 → 表示" || child.Field("色").Name() != "設定 → 表示::色" {
		t.Fatalf("child = %q, field = %q", child.Name(), child.Field("色").Name())
	}

	if child.Err() != nil || space.Separator() != " → " {
		t.Fatal("child construction changed parent or failed")
	}
}

// TestNamespaceEmptySeparatorSurvivesDerive verifies explicit concatenation
// remains configured through no-edit derivation and child publication.
func TestNamespaceEmptySeparatorSurvivesDerive(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[string]("app:", {
		DisableSeparator: true,
	})

	child := space.Derive().Subnamespace("display")

	if child.Separator() != "" || child.Field("theme").Name() != "app:displaytheme" {
		t.Fatalf("separator = %q, field = %q", child.Separator(), child.Field("theme").Name())
	}
}

// TestNamespaceInvalidAncestorsStayInvalid checks both missing roots and empty
// children remain invalid after nonempty compositions and separator overrides.
func TestNamespaceInvalidAncestorsStayInvalid(t *testing.T) {
	t.Parallel()

	for _, space := range []session.Namespace[int]{
		{}, session.NewNamespace[int](""), session.NewNamespace[int]("app").Subnamespace(""),
	} {
		child := space.Derive({
			Separator: "/",
		}).Subnamespace("valid")

		if !errors.Is(child.Err(), session.ErrInvalidField) {
			t.Fatalf("descendant error = %v", child.Err())
		}

		if !errors.Is(child.Field("value").Err(), session.ErrInvalidField) {
			t.Fatalf("leaf error = %v", child.Field("value").Err())
		}
	}
}

// TestNamespaceEmptyLeafIsInvalid verifies a nonempty composed physical name
// does not hide an empty local member declaration.
func TestNamespaceEmptyLeafIsInvalid(t *testing.T) {
	t.Parallel()

	field := session.NewNamespace[int]("app").Field("")

	if field.Name() != "app:" || !errors.Is(field.Err(), session.ErrInvalidField) {
		t.Fatalf("field = %q, %v", field.Name(), field.Err())
	}
}

// TestNamespaceLaterLiteralWinsAndPublishesDetached verifies each field of a
// later literal replaces the earlier one, an empty literal changes nothing, and
// a derived namespace never changes its parent or earlier leaves.
func TestNamespaceLaterLiteralWinsAndPublishesDetached(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[int]("app", {
		Separator: "/",
	}, {
		Separator: "|",
	}, {})

	derived := space.Derive({
		Separator: "~",
	})
	leaf := derived.Field("value")

	if space.Separator() != "|" || derived.Separator() != "~" || leaf.Name() != "app~value" {
		t.Fatalf("separators = %q, %q, leaf = %q", space.Separator(), derived.Separator(), leaf.Name())
	}
}

// TestNamespaceDisableSeparatorWinsOverSeparator verifies the concatenation
// choice takes precedence in the same literal and is inherited by children.
func TestNamespaceDisableSeparatorWinsOverSeparator(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[int]("app", {
		Separator:        "/",
		DisableSeparator: true,
	}).Subnamespace("child", {
		Separator: "-",
	})

	if got := space.Field("value").Name(); got != "appchild-value" {
		t.Fatalf("field = %q", got)
	}
}

// TestNamespaceInvalidConstructionKeepsError verifies options cannot repair an
// invalid root, an empty child or an invalid ancestor.
func TestNamespaceInvalidConstructionKeepsError(t *testing.T) {
	t.Parallel()

	edit := session.NamespaceOptions{
		Separator: "/",
	}
	space := session.NewNamespace[int]("", edit).Subnamespace("", edit).Derive(edit)

	if !errors.Is(space.Err(), session.ErrInvalidField) {
		t.Fatalf("error = %v", space.Err())
	}
}

// TestNamespaceNoLiteralsKeepInheritedSeparator verifies omitted and empty
// literal lists do not reset inherited settings.
func TestNamespaceNoLiteralsKeepInheritedSeparator(t *testing.T) {
	t.Parallel()

	var edits []session.NamespaceOptions
	space := session.NewNamespace[int]("app", edits...).Derive(edits...).Subnamespace("child", edits...)
	space = space.Derive([]session.NamespaceOptions{}...)

	if space.Err() != nil || space.Field("value").Name() != "app:child:value" {
		t.Fatalf("field = %q, error = %v", space.Field("value").Name(), space.Err())
	}
}

// TestNamespaceFormattingRedactsIdentity checks every formatting verb and slog
// resolution redacts both name and separator, while Name remains explicit.
func TestNamespaceFormattingRedactsIdentity(t *testing.T) {
	t.Parallel()

	space := session.NewNamespace[int]("private-prefix", {
		Separator: "private-separator",
	})

	text := fmt.Sprintf("%v %+v %#v %s %q", space, space, space, space, space)

	if strings.Contains(text, "private") || strings.Contains(slog.AnyValue(space).Resolve().String(), "private") {
		t.Fatal("namespace formatting exposed identity")
	}
}

// TestNamespaceRetypingRejected compiles invalid callers to keep namespace
// assignment, conversion, and leaf operations bound to the exact Go type.
func TestNamespaceRetypingRejected(t *testing.T) {
	t.Parallel()

	command := exec.CommandContext(t.Context(), "go", "test", "-gcflags=-e", "./testdata/namespaceretyping")

	output, err := command.CombinedOutput()

	if err == nil {
		t.Fatal("namespace retyping compiled")
	}

	for _, diagnostic := range []string{
		"cannot convert session.NewNamespace[string]",
		"cannot use session.NewNamespace[string]",
		"argument to current.Put[int]",
	} {
		if !strings.Contains(string(output), diagnostic) {
			t.Fatalf("missing %q diagnostic: %s", diagnostic, output)
		}
	}
}
