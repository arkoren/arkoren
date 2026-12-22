// Package style checks the Go 1.28 rework's literal layout rule (rule 3 of
// .agents/rework/go1.28.md): every non-empty composite literal without a type
// name, and every literal whose type name ends in Options, opens on its own
// line and holds one element per line.
//
// The check is syntactic. It parses files with go/parser and never type-checks,
// so it works on modules that do not build yet. Ordinary typed lists such as
// []string{"a", "b"} are outside the rule; their elided inner literals
// ([]T{{1, 2}}) are inside it.
//
// The rule also covers Go code written in comments, because examples teach the
// style. Two shapes are read: tab-indented comment blocks ("//\t" lines, which
// godoc renders as code) and one-line "// Example: code" comments. Each snippet
// is parsed as a statement list, then as declarations. A snippet that parses as
// neither (elided "..." code, shell, JSON, program output) is skipped, so prose
// and non-Go text are never flagged. Block literals are judged by the same
// layout test as code; any non-empty covered literal on an Example: line is a
// violation because the line cannot hold a multi-line literal.
//
// Enforcement is opt-in per module through one committed list (see [Enforced]),
// so modules that have not been migrated stay green while their violations are
// still counted.
//
// # Example
//
//	violations, err := style.Check("core", "./...")
//	for _, violation := range violations {
//		fmt.Println(violation) // core/http/server/server.go:42: literal ...
//	}
package style

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// optionsSuffix marks a type name whose literals the rule covers even when the
// type is written out.
const optionsSuffix = "Options"

// Violation is one literal that breaks the layout rule.
type Violation struct {
	// File is the slash-separated path as it was walked, relative to the
	// directory given to [Check] joined with that directory.
	File string
	// Line is the line of the literal's opening brace.
	Line int
	// Message says which part of the rule the literal breaks.
	Message string
}

// String formats the violation as file:line: message, the shape editors parse.
func (violation Violation) String() string {
	return fmt.Sprintf("%s:%d: %s", violation.File, violation.Line, violation.Message)
}

// Enforced reports whether module is listed in the file at path. The file has
// one module root per line; blank lines and lines starting with # are ignored.
// A missing file means no module is enforced, which is how the list starts.
func Enforced(path, module string) (bool, error) {
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == module {
			return true, nil
		}
	}

	return false, scanner.Err()
}

// Check parses the Go files of the module rooted at dir that match pattern and
// returns every layout violation, ordered by file and position. pattern is
// module relative: "./...", "./dir/..." or "./dir". Directories named
// testdata or vendor, hidden directories and nested modules are skipped, as the
// go command does. A file that does not parse is an error, not a violation.
func Check(dir, pattern string) ([]Violation, error) {
	start, recursive := dir, false

	switch {
	case pattern == "./..." || pattern == "...":
		recursive = true
	case strings.HasSuffix(pattern, "/..."):
		start, recursive = filepath.Join(dir, strings.TrimSuffix(pattern, "/...")), true
	default:
		start = filepath.Join(dir, pattern)
	}

	var violations []Violation
	fileSet := token.NewFileSet()
	err := filepath.WalkDir(start, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			skip := path != start && (name == "testdata" || name == "vendor" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_"))
			_, modErr := os.Stat(filepath.Join(path, "go.mod"))

			if skip || (path != dir && modErr == nil) || (path != start && !recursive) {
				return filepath.SkipDir
			}

			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution|parser.ParseComments)

		if err != nil {
			return err
		}
		name := filepath.ToSlash(path)
		violations = append(violations, inspect(fileSet, file, name)...)
		violations = append(violations, inspectComments(fileSet, file, name)...)

		return nil
	})

	return violations, err
}

// inspect walks one file and reports its covered literals that break the rule.
func inspect(fileSet *token.FileSet, file *ast.File, name string) []Violation {
	return literals(fileSet, file, func(line int, message string) Violation {
		return Violation{File: name, Line: line, Message: message}
	})
}

// literals walks node and returns a violation, built by report from the line of
// the opening brace and the message, for every covered literal that breaks the
// layout rule.
func literals(fileSet *token.FileSet, node ast.Node, report func(line int, message string) Violation) []Violation {
	var violations []Violation

	ast.Inspect(node, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)

		if !ok || len(literal.Elts) == 0 || !covered(literal.Type) {
			return true
		}
		if message := layout(fileSet, literal); message != "" {
			violations = append(violations, report(fileSet.Position(literal.Lbrace).Line, message))
		}

		return true
	})

	return violations
}

// layout returns what is wrong with the layout of a non-empty literal, or ""
// when it opens on its own line and holds one element per line.
func layout(fileSet *token.FileSet, literal *ast.CompositeLit) string {
	open := fileSet.Position(literal.Lbrace).Line
	closing := fileSet.Position(literal.Rbrace).Line

	switch {
	case open == closing:
		return "literal is on one line; give each element its own line"
	case fileSet.Position(literal.Elts[0].Pos()).Line == open:
		return "first element shares the opening brace's line"
	case fileSet.Position(literal.Elts[len(literal.Elts)-1].End()).Line == closing:
		return "last element shares the closing brace's line"
	}
	for index := 1; index < len(literal.Elts); index++ {
		if fileSet.Position(literal.Elts[index-1].End()).Line == fileSet.Position(literal.Elts[index].Pos()).Line {
			return "two elements share a line"
		}
	}

	return ""
}

// wrappers turn a snippet into a parsable file: first as the body of a function
// (statements), then as top-level declarations. lines is how many lines the
// wrapper puts before the snippet, which maps parser lines back to the comment.
var wrappers = []struct {
	prefix, suffix string
	lines          int
}{
	{
		"package p\nfunc _() {\n",
		"\n}\n",
		2,
	},
	{
		"package p\n",
		"\n",
		1,
	},
}

// exampleMarker starts a one-line example comment after the comment slashes.
const exampleMarker = " Example: "

// inspectComments reports covered literals in the Go snippets of file's line
// comments. A snippet is a run of tab-indented comment lines, or an "Example:"
// line together with the tab-indented lines that directly follow it and a
// closing line made only of brackets ("// })"). Violations
// carry the file line where the literal's opening brace sits.
func inspectComments(fileSet *token.FileSet, file *ast.File, name string) []Violation {
	var violations []Violation

	for _, group := range file.Comments {
		var block []string
		firstLine := 0
		example := false
		flush := func() {
			violations = append(violations, blockViolations(block, firstLine, name)...)
			block = nil
		}

		for _, comment := range group.List {
			text, ok := strings.CutPrefix(comment.Text, "//")
			line := fileSet.Position(comment.Slash).Line

			if !ok {
				flush()

				continue
			}
			if code, isExample := strings.CutPrefix(text, exampleMarker); isExample {
				flush()
				block, firstLine, example = []string{code}, line, true

				continue
			}
			if indented, isCode := strings.CutPrefix(text, "\t"); isCode {
				if block == nil {
					firstLine, example = line, false
				}
				block = append(block, indented)

				continue
			}
			if closing := strings.TrimSpace(text); example && block != nil && closing != "" && strings.Trim(closing, "})],") == "" {
				// The closing line of a multi-line Example: starts after a space.
				block = append(block, closing)

				continue
			}
			if strings.TrimSpace(text) == "" && block != nil {
				block = append(block, "")

				continue
			}
			flush()
		}
		flush()
	}

	return violations
}

// blockViolations reports the covered literals of one snippet whose first line
// is at firstLine. It parses the whole block; when that fails it parses each
// blank-line-separated chunk on its own, so a function followed by statements,
// or prose-free output next to code, still checks the parts that are Go. A
// single "Example:" line that is not Go is read by [truncatedExample].
func blockViolations(block []string, firstLine int, name string) []Violation {
	code := strings.Join(block, "\n")

	if found, parsed := snippet(code, firstLine, name); parsed {
		return found
	}
	if len(block) == 1 {
		return truncatedExample(code, firstLine, name)
	}

	var violations []Violation
	start := 0

	for index := 0; index <= len(block); index++ {
		if index < len(block) && strings.TrimSpace(block[index]) != "" {
			continue
		}
		found, _ := snippet(strings.Join(block[start:index], "\n"), firstLine+start, name)
		violations = append(violations, found...)
		start = index + 1
	}

	return violations
}

// snippet parses code and reports its covered literals through the layout
// test, with the line of each literal's opening brace in the file. firstLine is
// the file line of the snippet's first line. The second result is false when the
// code parses as neither a statement list nor a list of declarations (elided
// "..." code, shell, JSON, program output); such a snippet yields no violations.
func snippet(code string, firstLine int, name string) ([]Violation, bool) {
	if strings.TrimSpace(code) == "" {
		return nil, true
	}

	for _, wrapper := range wrappers {
		fileSet := token.NewFileSet()
		node, err := parser.ParseFile(fileSet, "", wrapper.prefix+code+wrapper.suffix, parser.SkipObjectResolution)

		if err != nil {
			continue
		}

		return literals(fileSet, node, func(line int, message string) Violation {
			return Violation{File: name, Line: firstLine + line - wrapper.lines - 1, Message: message}
		}), true
	}

	return nil, false
}

// truncatedExample is the fallback for an Example: comment that is not Go
// because it was cut short with "...". It scans tokens and reports an opening
// brace that starts a covered literal and has an element after it on the same
// line. The brace opens a literal without a type when it follows "(", "," ":"
// or another "{", and a typed one when it follows a name ending in Options. A
// "{...}" that only elides the contents is not reported, and neither is a brace
// that follows anything else (a function body, a struct type, a typed list).
func truncatedExample(code string, line int, name string) []Violation {
	var scan scanner.Scanner
	fileSet := token.NewFileSet()
	scan.Init(fileSet.AddFile("", fileSet.Base(), len(code)), []byte(code), func(token.Position, string) {}, 0)

	var violations []Violation
	previous, previousText := token.ILLEGAL, ""

	for {
		_, current, text := scan.Scan()

		if current == token.EOF {
			return violations
		}
		if current == token.LBRACE {
			_, next, _ := scan.Scan()
			opens := previous == token.LPAREN || previous == token.COMMA || previous == token.COLON || previous == token.LBRACE ||
				(previous == token.IDENT && strings.HasSuffix(previousText, optionsSuffix))

			if opens && next != token.RBRACE && next != token.ELLIPSIS && next != token.EOF {
				violations = append(violations, Violation{File: name, Line: line, Message: "literal is on one line; give each element its own line"})
			}
			current, text = next, ""
			if next == token.EOF {
				return violations
			}
		}
		previous, previousText = current, text
	}
}

// covered reports whether a literal with this type expression is under the
// rule: no type name at all, or a (possibly qualified or instantiated) type
// name ending in Options. Array, slice and map literals are typed lists.
func covered(typeExpr ast.Expr) bool {
	switch expr := typeExpr.(type) {
	case nil:
		return true
	case *ast.Ident:
		return strings.HasSuffix(expr.Name, optionsSuffix)
	case *ast.SelectorExpr:
		return strings.HasSuffix(expr.Sel.Name, optionsSuffix)
	case *ast.IndexExpr:
		return covered(expr.X)
	case *ast.IndexListExpr:
		return covered(expr.X)
	}

	return false
}
