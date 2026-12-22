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
		file, err := parser.ParseFile(fileSet, path, nil, parser.SkipObjectResolution)

		if err != nil {
			return err
		}
		violations = append(violations, inspect(fileSet, file, filepath.ToSlash(path))...)

		return nil
	})

	return violations, err
}

// inspect walks one file and reports its covered literals that break the rule.
func inspect(fileSet *token.FileSet, file *ast.File, name string) []Violation {
	var violations []Violation

	ast.Inspect(file, func(node ast.Node) bool {
		literal, ok := node.(*ast.CompositeLit)

		if !ok || len(literal.Elts) == 0 || !covered(literal.Type) {
			return true
		}
		open := fileSet.Position(literal.Lbrace).Line
		closing := fileSet.Position(literal.Rbrace).Line
		message := ""

		switch {
		case open == closing:
			message = "literal is on one line; give each element its own line"
		case fileSet.Position(literal.Elts[0].Pos()).Line == open:
			message = "first element shares the opening brace's line"
		case fileSet.Position(literal.Elts[len(literal.Elts)-1].End()).Line == closing:
			message = "last element shares the closing brace's line"
		default:
			for index := 1; index < len(literal.Elts); index++ {
				if fileSet.Position(literal.Elts[index-1].End()).Line == fileSet.Position(literal.Elts[index].Pos()).Line {
					message = "two elements share a line"

					break
				}
			}
		}
		if message != "" {
			violations = append(violations, Violation{File: name, Line: open, Message: message})
		}

		return true
	})

	return violations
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
