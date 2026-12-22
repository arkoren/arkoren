package layout

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"arkoren.dev/cmd/arkoren/internal/console"
)

// addUses returns the content of a process root's file with one
// `compose.Use(bootstrap.Provider)` statement per provider inserted into
// Compose, the bootstrap import if the file lacks it, and the inserted
// statement texts. A provider the Compose already uses is skipped; when every
// provider is already used the content is returned unchanged with no statements.
//
// The statements go before the tail of Compose: the first top-level `if`
// statement (such as `if compose.App().Debug()` around bootstrap.MCP) or
// `compose.Use(bootstrap.Server)` or `compose.Use(bootstrap.Work)`, whichever
// comes first. Without a tail they
// are appended after the last statement; in an empty Compose they become its
// only statements. An existing bootstrap import keeps its local name. A new one
// goes into the import block as its own group after the last non-module import,
// or after the last import of this module.
//
// It returns a usage error naming rel when Compose is missing or does not take
// a named *application.Composer, when imports are not parenthesized, or when
// another package is already imported as bootstrap; nothing is partially edited.
func addUses(rel string, content []byte, module string, providers []string) ([]byte, []string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.ParseComments|parser.SkipObjectResolution)

	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", rel, err)
	}

	compose := composeDecl(file)
	param := ""

	if compose != nil {
		param = composerParamName(compose.Type, importName(file, applicationPackage))
	}

	if param == "" {
		return nil, nil, console.Fail(console.TypeUsage,
			[]console.Step{{
				Text: "Declare func Compose(compose *application.Composer) in " + rel + "; arkoren add inserts compose.Use calls only there",
			}},
			"%s has no func Compose(compose *application.Composer)", rel)
	}

	bootstrapPath := module + "/internal/bootstrap"
	imported := importName(file, bootstrapPath)
	bootstrap := cmp.Or(imported, "bootstrap")
	offset := func(pos token.Pos) int { return fset.Position(pos).Offset }

	var calls []string

	for _, provider := range providers {
		call := param + ".Use(" + bootstrap + "." + provider + ")"

		if imported == "" || !composeUses(compose, call) {
			calls = append(calls, call)
		}
	}

	if len(calls) == 0 {
		return content, nil, nil
	}

	var edits []textEdit

	if imported == "" {
		edit, err := importEdit(rel, file, content, module, offset)

		if err != nil {
			return nil, nil, err
		}

		edits = append(edits, edit)
	}

	serve := []string{param + ".Use(" + bootstrap + ".Server)", param + ".Use(" + bootstrap + ".Work)"}
	edits = append(edits, composeEdit(content, compose, serve, calls, offset))

	updated, err := applyEdits(content, edits)

	return updated, calls, err
}

// composeUses reports whether the body of compose has a top-level statement
// whose source text is call, such as compose.Use(bootstrap.Work).
func composeUses(compose *ast.FuncDecl, call string) bool {
	return slices.ContainsFunc(compose.Body.List, func(statement ast.Stmt) bool {
		expression, ok := statement.(*ast.ExprStmt)

		return ok && types.ExprString(expression.X) == call
	})
}

// composeDecl returns the top-level function Compose, or nil.
func composeDecl(file *ast.File) *ast.FuncDecl {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == "Compose" && fn.Recv == nil && fn.Body != nil {
			return fn
		}
	}

	return nil
}

// composeEdit builds the insertion of calls into compose, as described on
// [addUses]. serve lists the source texts of the statements that serve the
// process and so end the list of features.
func composeEdit(content []byte, compose *ast.FuncDecl, serve []string, calls []string, offset func(token.Pos) int) textEdit {
	statements := compose.Body.List
	anchor := slices.IndexFunc(statements, func(statement ast.Stmt) bool {
		if expression, ok := statement.(*ast.ExprStmt); ok {
			return slices.Contains(serve, types.ExprString(expression.X))
		}

		_, conditional := statement.(*ast.IfStmt)

		return conditional
	})

	if anchor < 0 {
		anchor = len(statements)
	}

	text := "\n\t" + strings.Join(calls, "\n\t")

	if anchor == 0 {
		// A blank line keeps the new statements apart from the tail they precede.
		if len(statements) > 0 {
			text += "\n"
		}

		return textEdit{offset(compose.Body.Lbrace) + 1, text}
	}

	return textEdit{endOfLine(content, offset(statements[anchor-1].End())), text}
}
