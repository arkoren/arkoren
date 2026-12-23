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

func TestElidedInnerLiteralInTypedListMayBeOneLine(t *testing.T) {
	t.Parallel()
	violations := check(t, map[string]string{"a.go": "package a\n\ntype T struct{ A, B int }\n\nvar v = []T{\n\t{1, 2},\n}\n"})

	if len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestNestedOneLineLiteralRules(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("x", 90)
	tests := map[string]struct {
		source string
		want   string
	}{
		"single element": {
			source: "f(1, {\n\tGrants: {manage},\n})",
		},
		"single record in a list": {
			source: "f(1, {\n\tTo: {{Name: \"Ana\", Email: \"ana@x.test\"}},\n})",
		},
		"flat record": {
			source: "f(1, {\n\tFrom: {Name: \"Acme\", Email: \"a@x.test\"},\n})",
		},
		"short list of values": {
			source: "f(1, {\n\tHosts: {\"a\", \"b\", \"c\", \"d\"},\n})",
		},
		"too many elements": {
			source: "f(1, {\n\tHosts: {\"a\", \"b\", \"c\", \"d\", \"e\"},\n})",
			want:   "several elements",
		},
		"two literals in one line": {
			source: "f(1, {\n\tTo: {{Name: \"Ana\"}, {Name: \"Ben\"}},\n})",
			want:   "several elements",
		},
		"literal inside a call": {
			source: "f(1, {\n\tGrants: {g(1, {A: 1})},\n})",
			want:   "one line",
		},
		"line too long": {
			source: "f(1, {\n\tName: {\"" + long + "\"},\n})",
			want:   "100 columns",
		},
		"function literal": {
			source: "f(1, {\n\tOn: {func() {}},\n})",
			want:   "several elements",
		},
		"multi-line nested literal stays clean": {
			source: "f(1, {\n\tGrants: {\n\t\tmanage,\n\t},\n})",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			violations := check(t, map[string]string{"a.go": "package a\n\nfunc g() {\n\t" + strings.ReplaceAll(test.source, "\n", "\n\t") + "\n}\n"})

			if test.want == "" && len(violations) != 0 {
				t.Fatalf("violations = %v, want none", violations)
			}
			if test.want != "" && (len(violations) == 0 || !strings.Contains(violations[0].Message, test.want)) {
				t.Fatalf("violations = %v, want %q", violations, test.want)
			}
		})
	}
}

func TestLiteralAfterReturnAndAssignmentIsOuter(t *testing.T) {
	t.Parallel()
	source := "package a\n\nfunc g() any {\n\tvar x = {A: 1}\n\treturn {A: 1}\n}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 2 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestLiteralInCallInsideLiteralIsOuter(t *testing.T) {
	t.Parallel()
	source := "package a\n\nfunc g() {\n\tf(1, {\n\t\tHook: func() { h({A: 1}) },\n\t})\n}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 5 {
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
	bad := "package a\n\nvar v = g({A: 1})\n"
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
	bad := "package a\n\nvar v = g({A: 1})\n"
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

func TestExampleLineLiteralIsReported(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n// Example: f(1, {A: 1})\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 5 || !strings.Contains(violations[0].Message, "one line") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestExampleLineNestedLiteralIsClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n// Example: _ = f({\n//\tTo: {{Name: \"Ana\"}},\n// })\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestIndentedBlockCountsTheCommentPrefixInTheWidth(t *testing.T) {
	t.Parallel()
	value := strings.Repeat("x", 82)
	clean := "package a\n\n// F does f.\n//\n//\tf({\n//\t\tA: {\"" + value + "\"},\n//\t})\nfunc F() {}\n"
	long := "package a\n\n// F does f.\n//\n//\tf({\n//\t\tA: {\"" + value + "xx\"},\n//\t})\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": clean}); len(violations) != 0 {
		t.Fatalf("clean violations = %v", violations)
	}
	if violations := check(t, map[string]string{"a.go": long}); len(violations) != 1 || !strings.Contains(violations[0].Message, "100 columns") {
		t.Fatalf("long violations = %v", violations)
	}
}

func TestExampleLineWithTypedListAndEmptyLiteralIsClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n// Example: f([]string{\"a\", \"b\"}, map[string]int{\"a\": 1}, {})\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestIndentedBlockLiteralIsReportedAtItsLine(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tx := 1\n//\tf(x, {\n//\t\tA: 1, B: 2,\n//\t})\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 6 || !strings.Contains(violations[0].Message, "two elements") {
		t.Fatalf("violations = %v", violations)
	}
}

func TestIndentedBlockWithOptionsTypeIsReported(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tvar v = server.Options{Addr: \":80\"}\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 5 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestIndentedBlockDeclarationsAreRead(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tvar v = f({A: 1})\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 5 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestBlankCommentLineKeepsOneBlock(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tx := 1\n//\n//\tf({A: 1})\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 7 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestCleanMultiLineBlockIsClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tf(1, {\n//\t\tA: 1,\n//\t\tB: {\n//\t\t\tC,\n//\t\t},\n//\t})\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestUnparsableAndNonGoSnippetsAreSkipped(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tf(x, {A: 1}, ...)\n//\n//\t{\"a\": 1}\n//\n//\t$ arkoren new {a}\n//\n// Example: f(x, ...\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestProseAndSpaceIndentedTextAreNotCode(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f. Use it like f({A: 1}) in prose.\n//\n//  - item f({A: 1})\n//    more {A: 1}\n/*\n\tf({A: 1})\n*/\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestCommentInsideFunctionBodyIsChecked(t *testing.T) {
	t.Parallel()
	source := "package a\n\nfunc F() {\n\t//\tf({A: 1})\n}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 4 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestTruncatedExampleWithUntypedLiteralIsReported(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n// Example: f(ctx, {Delay: time.Hour, Key: \"k...\n// Example: g(server.Options{Addr: \":80\"}, ...\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 2 || violations[0].Line != 5 || violations[1].Line != 6 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestTruncatedExampleWithTypedStructEmptyAndElidedContentsIsClean(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n// Example: if ok { f(session.Event{A: 1}, {}, {...}, []string{\"a\"}, ...\n// Example: for _, x := range xs { fmt.Println(x) } }}...\nfunc F() {}\n"

	if violations := check(t, map[string]string{"a.go": source}); len(violations) != 0 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestExampleHeaderWithIndentedContinuationIsOneSnippet(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// Example: _ = f({\n//\tDetail: 1,\n// })\nfunc F() {}\n\n// Example: _ = f({\n//\tDetail: 1, B: 2,\n// })\nfunc G() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 8 {
		t.Fatalf("violations = %v", violations)
	}
}

func TestUnparsableBlockIsCheckedByBlankSeparatedChunks(t *testing.T) {
	t.Parallel()
	source := "package a\n\n// F does f.\n//\n//\tfunc g() {\n//\t\treturn\n//\t}\n//\n//\tf({A: 1})\nfunc F() {}\n"
	violations := check(t, map[string]string{"a.go": source})

	if len(violations) != 1 || violations[0].Line != 9 {
		t.Fatalf("violations = %v", violations)
	}
}
