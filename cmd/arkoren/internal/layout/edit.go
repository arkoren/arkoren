package layout

import (
	"bytes"
	"cmp"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"

	"arkoren.dev/cmd/arkoren/internal/console"
)

// textEdit inserts text at a byte offset of the original content.
type textEdit struct {
	offset int
	text   string
}

// applyEdits returns content with every edit inserted, then gofmt-formatted.
// Edits are applied from the highest offset down so earlier offsets stay
// valid. The formatted result is also the syntax check: if an insertion broke
// the file, the error says so instead of writing it.
func applyEdits(content []byte, edits []textEdit) ([]byte, error) {
	slices.SortStableFunc(edits, func(left, right textEdit) int { return right.offset - left.offset })

	for _, edit := range edits {
		content = slices.Concat(content[:edit.offset], []byte(edit.text), content[edit.offset:])
	}

	formatted, err := format.Source(content)

	if err != nil {
		return nil, fmt.Errorf("format edited source: %w", err)
	}

	return formatted, nil
}

// endOfLine returns the offset of the newline that ends the line holding
// offset, or the end of content when the last line has no newline.
func endOfLine(content []byte, offset int) int {
	if index := bytes.IndexByte(content[offset:], '\n'); index >= 0 {
		return offset + index
	}

	return len(content)
}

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

// importEdit builds the insertion of the module's internal/bootstrap import into
// file, as its own group after the last non-module import or directly after the
// last import of module. It returns a usage error naming rel when another
// package is already imported as bootstrap or the file has no parenthesized
// import block.
func importEdit(rel string, file *ast.File, content []byte, module string, offset func(token.Pos) int) (textEdit, error) {
	if slices.ContainsFunc(file.Imports, func(spec *ast.ImportSpec) bool { return importSpecName(spec) == "bootstrap" }) {
		return textEdit{}, console.UsageError("%s already imports another package as bootstrap", rel)
	}

	anchor := importAnchor(file, module)

	if anchor == nil {
		return textEdit{}, console.UsageError("%s has no parenthesized import block to extend", rel)
	}

	separator := "\n\t"

	if value, _ := strconv.Unquote(anchor.Path.Value); !strings.HasPrefix(value, module+"/") {
		separator = "\n\n\t"
	}

	return textEdit{endOfLine(content, offset(anchor.End())), separator + strconv.Quote(module+"/internal/bootstrap")}, nil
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

// importSpecName returns the name an import spec binds in the file.
func importSpecName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	value, err := strconv.Unquote(spec.Path.Value)

	if err != nil {
		return ""
	}

	return path.Base(value)
}

// importAnchor returns the import spec after which a new import goes: the last
// import of module, else the last import of the first parenthesized block.
// It returns nil when the file has no parenthesized import block.
func importAnchor(file *ast.File, module string) *ast.ImportSpec {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)

		if !ok || gen.Tok != token.IMPORT || !gen.Lparen.IsValid() {
			continue
		}

		anchor := gen.Specs[len(gen.Specs)-1].(*ast.ImportSpec)

		for _, spec := range gen.Specs {
			if value, _ := strconv.Unquote(spec.(*ast.ImportSpec).Path.Value); strings.HasPrefix(value, module+"/") {
				anchor = spec.(*ast.ImportSpec)
			}
		}

		return anchor
	}

	return nil
}

// addListElement returns content with element appended to the slice literal
// returned by the function All, formatted. The literal may be empty, written
// on one line, or multi-line with or without a trailing comma. It returns a
// usage error naming rel when All does not return a single composite literal.
func addListElement(rel string, content []byte, element string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.SkipObjectResolution)

	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", rel, err)
	}

	literal := returnedLiteral(file, "All")

	if literal == nil {
		return nil, console.UsageError("%s: func All must return a slice literal for arkoren add to append to", rel)
	}

	return appendElements(fset, content, literal, []string{element})
}

// appendElements returns content with each element appended to the list
// literal, in order, formatted. The literal may be empty, written on one line,
// or multi-line with or without a trailing comma; each element gets its own
// line, and a one-line literal is first spread over lines.
func appendElements(fset *token.FileSet, content []byte, literal *ast.CompositeLit, elements []string) ([]byte, error) {
	tokens := fset.File(literal.Pos())
	point := tokens.Offset(literal.Lbrace) + 1
	prefix := ""

	var edits []textEdit

	if count := len(literal.Elts); count > 0 {
		// A list written on one line moves its first element to its own line.
		if tokens.Line(literal.Lbrace) == tokens.Line(literal.Elts[0].Pos()) {
			edits = append(edits, textEdit{point, "\n\t"})
		}

		point = tokens.Offset(literal.Elts[count-1].End())
		rest := bytes.TrimLeft(content[point:], " \t")

		if bytes.HasPrefix(rest, []byte(",")) {
			point += len(content[point:]) - len(rest) + 1
		} else {
			prefix = ","
		}
	}

	text := prefix + "\n\t" + strings.Join(elements, ",\n\t") + ","

	if tokens.Line(tokens.Pos(point)) == tokens.Line(literal.Rbrace) {
		text += "\n"
	}

	return applyEdits(content, append(edits, textEdit{point, text}))
}

// returnedLiteral returns the composite literal of the first single-result
// return statement in the top-level function name, or nil.
func returnedLiteral(file *ast.File, name string) *ast.CompositeLit {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)

		if !ok || fn.Name.Name != name || fn.Recv != nil || fn.Body == nil {
			continue
		}

		for _, statement := range fn.Body.List {
			if result, ok := statement.(*ast.ReturnStmt); ok && len(result.Results) == 1 {
				literal, _ := result.Results[0].(*ast.CompositeLit)

				return literal
			}
		}
	}

	return nil
}

// iamPackage is the import path of the identity module whose options literal
// [addProviders] extends.
const iamPackage = "arkoren.dev/ark/iam"

// statementText returns the source text of the expression of an expression
// statement, or "" for any other statement.
func statementText(statement ast.Stmt) string {
	if expression, ok := statement.(*ast.ExprStmt); ok {
		return types.ExprString(expression.X)
	}

	return ""
}

// providerLiteral returns the function literal passed to application.Provide
// by the top-level variable name, or nil when the variable has another shape.
func providerLiteral(file *ast.File, name string) *ast.FuncLit {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)

		if !ok || gen.Tok != token.VAR {
			continue
		}

		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)

			if !ok || len(value.Names) != 1 || value.Names[0].Name != name || len(value.Values) != 1 {
				continue
			}

			if call, ok := value.Values[0].(*ast.CallExpr); ok && len(call.Args) > 0 {
				literal, _ := call.Args[len(call.Args)-1].(*ast.FuncLit)

				return literal
			}
		}
	}

	return nil
}

// addIAMMigrations returns the content of the file declaring the Migrator
// provider with `compose.Require(migrator.Add(compose.Use(IAM).Migrations()...))`
// inserted after its last `compose.Require(migrator.Add(...))` statement,
// formatted, and the inserted statement. The statement is not inserted twice:
// when it is present the content is returned unchanged with no statements. The
// names of the composer and the migrator are those the provider uses.
//
// It returns [errNoInsertionPoint] when the Migrator is not an
// application.Provide of a function taking a *application.Composer, or has no
// `Require(<migrator>.Add(...))` statement to follow.
func addIAMMigrations(rel string, content []byte) ([]byte, []string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.SkipObjectResolution)

	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", rel, err)
	}

	literal := providerLiteral(file, "Migrator")

	if literal == nil {
		return nil, nil, errNoInsertionPoint
	}

	composer := composerParamName(literal.Type, importName(file, applicationPackage))
	last := -1
	migrator := ""

	for index, statement := range literal.Body.List {
		if name := addedMigrator(statement, composer); name != "" {
			last = index
			migrator = name
		}
	}

	if last < 0 {
		return nil, nil, errNoInsertionPoint
	}

	call := composer + ".Require(" + migrator + ".Add(" + composer + ".Use(IAM).Migrations()...))"

	if slices.ContainsFunc(literal.Body.List, func(statement ast.Stmt) bool { return statementText(statement) == call }) {
		return content, nil, nil
	}

	offset := fset.Position(literal.Body.List[last].End()).Offset
	updated, err := applyEdits(content, []textEdit{{
		endOfLine(content, offset),
		"\n\t" + call,
	}})

	return updated, []string{call}, err
}

// addedMigrator returns the name of the migrator in a statement of the form
// composer.Require(migrator.Add(...)), or "" for any other statement.
func addedMigrator(statement ast.Stmt, composer string) string {
	expression, ok := statement.(*ast.ExprStmt)

	if !ok {
		return ""
	}

	require, ok := expression.X.(*ast.CallExpr)

	if !ok || len(require.Args) != 1 || !isSelector(require.Fun, composer, "Require") {
		return ""
	}

	add, ok := require.Args[0].(*ast.CallExpr)

	if !ok {
		return ""
	}

	selector, ok := add.Fun.(*ast.SelectorExpr)

	if !ok || selector.Sel.Name != "Add" {
		return ""
	}

	receiver, ok := selector.X.(*ast.Ident)

	if !ok {
		return ""
	}

	return receiver.Name
}

// isSelector reports whether expression is the selector receiver.name on a
// plain identifier.
func isSelector(expression ast.Expr, receiver, name string) bool {
	selector, ok := expression.(*ast.SelectorExpr)

	if !ok || selector.Sel.Name != name {
		return false
	}

	identifier, ok := selector.X.(*ast.Ident)

	return ok && identifier.Name == receiver
}

// addProviders returns the content of the file declaring the IAM provider with
// one iam.NewProvider entry per client appended to the Providers list of the
// options literal it passes to iam.New, formatted, and a one-line label of each
// inserted entry for the report. A
// client whose entry the list already has is skipped; when every client is
// present the content is returned unchanged with no entries. The Providers
// field is added after the last field of the literal when it is missing, and
// the new entries go after the last existing one otherwise.
//
// It returns [errNoInsertionPoint] when the file has no iam.New call inside a
// function taking a *application.Composer whose last argument is a literal
// with fields, or when Providers holds something other than a list literal.
func addProviders(rel string, content []byte, clients []oauthClient) ([]byte, []string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, content, parser.SkipObjectResolution)

	if err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", rel, err)
	}

	options, composer := iamOptions(file)

	if options == nil {
		return nil, nil, errNoInsertionPoint
	}

	pkg := importName(file, iamPackage)
	list, err := providersList(options)

	if err != nil {
		return nil, nil, err
	}

	var elements, labels []string

	for _, client := range clients {
		if list == nil || !listHasClient(list, pkg, composer, client) {
			elements = append(elements, client.element(pkg, composer, false))
			labels = append(labels, client.element(pkg, composer, true))
		}
	}

	if len(elements) == 0 {
		return content, nil, nil
	}

	if list != nil {
		updated, err := appendElements(fset, content, list, elements)

		return updated, labels, err
	}

	text := "Providers: {\n" + strings.Join(elements, ",\n") + ",\n},"
	updated, err := applyEdits(content, []textEdit{fieldEdit(fset, content, options, text)})

	return updated, labels, err
}

// iamOptions returns the composite literal that the iam.New call of file
// receives as its last argument, with the name of the composer parameter of the
// function that contains the call, or nil. The literal is written without a
// type name or as iam.Options.
func iamOptions(file *ast.File) (*ast.CompositeLit, string) {
	application := importName(file, applicationPackage)
	module := importName(file, iamPackage)

	var options *ast.CompositeLit

	composer := ""

	ast.Inspect(file, func(node ast.Node) bool {
		outer, ok := node.(*ast.FuncLit)

		if !ok || options != nil {
			return options == nil
		}

		name := composerParamName(outer.Type, application)

		if name == "" {
			return true
		}

		ast.Inspect(outer.Body, func(inner ast.Node) bool {
			call, ok := inner.(*ast.CallExpr)

			if !ok || options != nil || len(call.Args) == 0 || !isSelector(call.Fun, module, "New") {
				return options == nil
			}

			options, _ = call.Args[len(call.Args)-1].(*ast.CompositeLit)
			composer = name

			return false
		})

		return options == nil
	})

	return options, composer
}

// providersList returns the list literal of the Providers field of options, or
// nil when the field is absent. It returns [errNoInsertionPoint] when Providers holds anything but a list
// literal, such as a variable, which the edit cannot extend.
func providersList(options *ast.CompositeLit) (*ast.CompositeLit, error) {
	for _, element := range options.Elts {
		pair, ok := element.(*ast.KeyValueExpr)

		if !ok {
			return nil, errNoInsertionPoint
		}

		if key, ok := pair.Key.(*ast.Ident); ok && key.Name == "Providers" {
			list, ok := pair.Value.(*ast.CompositeLit)

			if !ok {
				return nil, errNoInsertionPoint
			}

			return list, nil
		}
	}

	return nil, nil
}

// listHasClient reports whether list already holds the Providers entry of
// client: a pkg.NewProvider call whose first argument is composer.Use(Client).
func listHasClient(list *ast.CompositeLit, pkg, composer string, client oauthClient) bool {
	use := composer + ".Use(" + client.identifier + ")"

	return slices.ContainsFunc(list.Elts, func(element ast.Expr) bool {
		call, ok := element.(*ast.CallExpr)

		return ok && isSelector(call.Fun, pkg, "NewProvider") && len(call.Args) > 0 && types.ExprString(call.Args[0]) == use
	})
}

// fieldEdit builds the insertion of text, one field, after the last element of
// options, adding the comma the previous field lacks. An empty literal gets the
// field on its own line.
func fieldEdit(fset *token.FileSet, content []byte, options *ast.CompositeLit, text string) textEdit {
	tokens := fset.File(options.Pos())

	if len(options.Elts) == 0 {
		return textEdit{tokens.Offset(options.Lbrace) + 1, "\n" + text + "\n"}
	}

	point := tokens.Offset(options.Elts[len(options.Elts)-1].End())
	rest := bytes.TrimLeft(content[point:], " \t")

	if bytes.HasPrefix(rest, []byte(",")) {
		point += len(content[point:]) - len(rest) + 1

		return textEdit{point, "\n" + text}
	}

	return textEdit{point, ",\n" + text + "\n"}
}
