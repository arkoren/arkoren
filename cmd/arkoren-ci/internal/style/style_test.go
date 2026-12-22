package style_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"arkoren.dev/cmd/arkoren-ci/internal/style"
)

// module writes files (name to content) into a fresh directory and returns it.
func module(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

// check runs the whole module and returns "file:line" keys with messages.
func check(t *testing.T, files map[string]string) []style.Violation {
	t.Helper()
	violations, err := style.Check(module(t, files), "./...")

	if err != nil {
		t.Fatal(err)
	}

	return violations
}

func TestElidedLiteralOnOneLineIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\nfunc f(any, any) {}\n\nfunc g() {\n\tf(1, {A: 1})\n}\n"})

	if len(violations) != 1 || violations[0].Line != 6 || !strings.Contains(violations[0].Message, "one line") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestOptionsLiteralOnOneLineIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype ServerOptions struct{ A int }\n\nvar v = ServerOptions{A: 1}\n"})

	if len(violations) != 1 || violations[0].Line != 5 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestQualifiedOptionsLiteralIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\nimport \"example.com/x\"\n\nvar v = x.Options{A: 1}\n"})

	if len(violations) != 1 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestFirstElementOnOpeningLineIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype Options struct{ A, B int }\n\nvar v = Options{A: 1,\n\tB: 2,\n}\n"})

	if len(violations) != 1 || !strings.Contains(violations[0].Message, "opening") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestLastElementOnClosingLineIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype Options struct{ A, B int }\n\nvar v = Options{\n\tA: 1,\n\tB: 2}\n"})

	if len(violations) != 1 || !strings.Contains(violations[0].Message, "closing") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestTwoElementsOnOneLineAreReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype Options struct{ A, B, C int }\n\nvar v = Options{\n\tA: 1, B: 2,\n\tC: 3,\n}\n"})

	if len(violations) != 1 || !strings.Contains(violations[0].Message, "two elements") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestElidedInnerLiteralInTypedListIsReported(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype T struct{ A, B int }\n\nvar v = []T{\n\t{1, 2},\n}\n"})

	if len(violations) != 1 || violations[0].Line != 6 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestMultiLineLiteralsAreClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\ntype Options struct{ A, B int }\ntype T struct{ A, B int }\n\nvar v = Options{\n\tA: 1,\n\tB: 2,\n}\n\nvar w = []T{\n\t{\n\t\t1,\n\t\t2,\n\t},\n}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestEmptyAndTypedListsAreClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\ntype Options struct{ A int }\ntype T struct{ A int }\n\nvar a = Options{}\nvar b = []string{\"a\", \"b\"}\nvar c = map[string]int{\"a\": 1}\nvar d = T{A: 1}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestTestdataAndNestedModulesAreSkipped(t *testing.T) {
	t.Parallel()
	bad := "package a\n\nvar v = []struct{ A int }{{1}}\n"
	violations := check(t, map[string]string{
		"testdata/a.go": bad,
		"nested/go.mod": "module example.com/nested\n",
		"nested/a.go":   bad,
	})

	if len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestPackagePatternLimitsTheWalk(t *testing.T) {
	t.Parallel()
	bad := "package a\n\nvar v = []struct{ A int }{{1}}\n"
	root := module(t, map[string]string{"a/a.go": bad, "b/b.go": bad})
	violations, err := style.Check(root, "./a/...")

	if err != nil || len(violations) != 1 || !strings.HasSuffix(violations[0].File, "a/a.go") {
		t.Fatalf("violations = %v, err = %v", violations, err)
	}
}

func TestEnforcedReadsTheList(t *testing.T) {
	t.Parallel()
	path := filepath.Join(module(t, map[string]string{"list": "# modules\n\ncore\n"}), "list")

	enforced, err := style.Enforced(path, "core")
	if err != nil || !enforced {
		t.Fatalf("core: %v, %v", enforced, err)
	}
	enforced, err = style.Enforced(path, "driver/redis")
	if err != nil || enforced {
		t.Fatalf("driver/redis: %v, %v", enforced, err)
	}
}

func TestEnforcedMissingFileEnforcesNothing(t *testing.T) {
	t.Parallel()
	enforced, err := style.Enforced(filepath.Join(t.TempDir(), "absent"), "core")

	if err != nil || enforced {
		t.Fatalf("enforced = %v, err = %v", enforced, err)
	}
}
