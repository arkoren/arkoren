// Command gen writes wrappers.go: the chain methods that every schema type
// shares, each forwarding to the common rule state in base.go. Run it with go
// generate in the validate module.
package main

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"strings"
	"text/template"
)

// role describes one concrete schema type that receives the shared chain
// methods. Every substitution ties the role to its exact validated Go type so
// that generated signatures and executable-looking examples stay consistent.
type role struct {
	// Name is the published schema type, such as StringSchema.
	Name string
	// Use supplies the type arguments at references, such as "[S]".
	Use string
	// T is the exact Go value type the schema validates.
	T string
	// NoDefault omits the shared Default method for roles whose handwritten
	// Default copies its container.
	NoDefault bool
	// Seal marks the role whose chain methods must recompile the struct plan
	// after changing its rules.
	Seal bool
	// Ctor is the constructor expression used in examples.
	Ctor string
	// Type is the Go type written in the example form struct.
	Type string
	// Value is a deterministic value for the Default example.
	Value string
}

// method describes one shared setting and its generated documentation.
type method struct {
	// Name is the generated method name.
	Name string
	// Params is the Go parameter list; {{.T}} expands to the validated type and
	// {{.Name}} to the schema type.
	Params string
	// Call is the base expression whose result replaces the schema's rules.
	Call string
	// Doc is the caller-facing behavior text placed before the example.
	Doc string
	// Args is the argument list shown in the example.
	Args string
	// Sibling marks methods whose example needs a sibling field in a struct.
	Sibling bool
	// SkipDefault omits the method for roles flagged NoDefault.
	SkipDefault bool
}

// roles lists the schema types in generated output order.
var roles = []role{
	{
		Name:  "StringSchema",
		Use:   "[S]",
		T:     "S",
		Ctor:  "validate.String()",
		Type:  "string",
		Value: `"Ada"`,
	},
	{
		Name:  "IntSchema",
		Use:   "[N]",
		T:     "N",
		Ctor:  "validate.Int()",
		Type:  "int",
		Value: "3",
	},
	{
		Name:  "UintSchema",
		Use:   "[N]",
		T:     "N",
		Ctor:  "validate.Uint()",
		Type:  "uint",
		Value: "3",
	},
	{
		Name:  "FloatSchema",
		Use:   "[N]",
		T:     "N",
		Ctor:  "validate.Float()",
		Type:  "float64",
		Value: "3.5",
	},
	{
		Name:  "BoolSchema",
		Use:   "[B]",
		T:     "B",
		Ctor:  "validate.Bool()",
		Type:  "bool",
		Value: "true",
	},
	{
		Name:  "TimeSchema",
		T:     "time.Time",
		Ctor:  "validate.Time()",
		Type:  "time.Time",
		Value: "time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)",
	},
	{
		Name:  "TextSchema",
		Use:   "[T]",
		T:     "T",
		Ctor:  "validate.Text[validate.Duration]()",
		Type:  "validate.Duration",
		Value: "validate.Duration(time.Second)",
	},
	{
		Name:  "AnySchema",
		T:     "any",
		Ctor:  "validate.Any()",
		Type:  "any",
		Value: `"Ada"`,
	},
	{
		Name:      "FileSchema",
		T:         "*multipart.FileHeader",
		NoDefault: true,
		Ctor:      "validate.File()",
		Type:      "*multipart.FileHeader",
	},
	{
		Name:      "SliceSchema",
		Use:       "[E]",
		T:         "[]E",
		NoDefault: true,
		Ctor:      "validate.Slice(validate.String())",
		Type:      "[]string",
	},
	{
		Name:      "MapSchema",
		Use:       "[K, V]",
		T:         "map[K]V",
		NoDefault: true,
		Ctor:      "validate.Map(validate.String(), validate.String())",
		Type:      "map[string]string",
	},
	{
		Name:      "PtrSchema",
		Use:       "[T]",
		T:         "*T",
		NoDefault: true,
		Ctor:      "validate.Ptr(validate.String())",
		Type:      "*string",
	},
	{
		Name:  "StructSchema",
		Use:   "[T]",
		T:     "T",
		Seal:  true,
		Ctor:  "validate.Struct[Name]({\n\"First\": validate.String(),\n})",
		Type:  "Name",
		Value: "Name{\nFirst: \"Ada\",\n}",
	},
}

// methods lists the shared settings in generated output order.
var methods = []method{
	{
		Name: "Required",
		Call: "schema.requireValue()",
		Doc: `Required fails when the value is absent. Absent means zero, or nil
for pointers, slices and maps. It cannot be combined with Default.`,
	},
	{
		Name:        "Default",
		Params:      "value {{.T}}",
		Call:        "schema.setDefault(func() {{.T}} {\nreturn value\n})",
		SkipDefault: true,
		Args:        "{{.Value}}",
		Doc: `Default sets the value Parse uses when the prepared input is absent.
Registered defaults are checked while a Struct is built; standalone defaults
are checked by execution, not metadata export. Input normalizers run before
default selection and do not run again on the selected default. Arbitrary
default objects retain application ownership. Default cannot be combined with
Required.`,
	},
	{
		Name:   "Check",
		Params: "fn func(context.Context, {{.T}}) error",
		Call:   "schema.check(fn)",
		Args:   "func(_ context.Context, value {{.Type}}) error {\nreturn nil\n}",
		Doc: `Check adds a custom rule that runs only for present values. Return
[Fail] (or [At] in a Struct check) to report a violation; any other
error aborts validation and is returned to the caller unchanged.`,
	},
	{
		Name:    "When",
		Params:  "condition Condition, rule {{.Name}}",
		Call:    "schema.when(condition, rule)",
		Args:    `validate.Present("Enabled"), {{.Ctor}}.Required()`,
		Sibling: true,
		Doc: `When applies the rules of rule when the condition holds for the enclosing
struct. The extra rules run in place, in the order written, and see defaults
and exclusions like the rest of the chain. Only the rules of rule are used,
so build it from the same constructor as the receiver.`,
	},
	{
		Name: "Bail",
		Call: "schema.setBail()",
		Doc: `Bail stops checking this value at its first failure. By default every
failure is reported.`,
	},
	{
		Name:    "RequiredIf",
		Params:  "condition Condition",
		Call:    "schema.conditional(opRequiredIf, condition)",
		Args:    `validate.Present("Enabled")`,
		Sibling: true,
		Doc:     `RequiredIf fails when the value is absent and the condition holds.`,
	},
	{
		Name:    "RequiredUnless",
		Params:  "condition Condition",
		Call:    "schema.conditional(opRequiredUnless, condition)",
		Args:    `validate.Present("Enabled")`,
		Sibling: true,
		Doc:     `RequiredUnless fails when the value is absent and the condition does not hold.`,
	},
	{
		Name:    "RequiredWith",
		Params:  "fields ...string",
		Call:    "schema.presence(opRequiredWith, fields)",
		Args:    `"Peer"`,
		Sibling: true,
		Doc: `RequiredWith fails when the value is absent and any of the sibling
fields is present.`,
	},
	{
		Name:    "RequiredWithAll",
		Params:  "fields ...string",
		Call:    "schema.presence(opRequiredWithAll, fields)",
		Args:    `"Peer"`,
		Sibling: true,
		Doc: `RequiredWithAll fails when the value is absent and all of the sibling
fields are present.`,
	},
	{
		Name:    "RequiredWithout",
		Params:  "fields ...string",
		Call:    "schema.presence(opRequiredWithout, fields)",
		Args:    `"Peer"`,
		Sibling: true,
		Doc: `RequiredWithout fails when the value is absent and any of the sibling
fields is absent.`,
	},
	{
		Name:    "ProhibitedIf",
		Params:  "condition Condition",
		Call:    "schema.conditional(opProhibitedIf, condition)",
		Args:    `validate.Present("Enabled")`,
		Sibling: true,
		Doc:     `ProhibitedIf fails when the value is present and the condition holds.`,
	},
	{
		Name:    "ProhibitedUnless",
		Params:  "condition Condition",
		Call:    "schema.conditional(opProhibitedUnless, condition)",
		Args:    `validate.Present("Enabled")`,
		Sibling: true,
		Doc:     `ProhibitedUnless fails when the value is present and the condition does not hold.`,
	},
	{
		Name:    "ExcludeIf",
		Params:  "condition Condition",
		Call:    "schema.conditional(opExcludeIf, condition)",
		Args:    `validate.Present("Enabled")`,
		Sibling: true,
		Doc: `ExcludeIf treats the value as absent, and clears it, when the condition holds.
Later ordinary value constraints skip absence, but later presence constraints
still observe it and can report violations. Unconditional preparation may
already have run before this rule is evaluated.`,
	},
	{
		Name:    "EqField",
		Params:  "field string",
		Call:    "schema.relate(relEq, field)",
		Args:    `"Peer"`,
		Sibling: true,
		Doc:     `EqField requires the value to equal the sibling field of the same type.`,
	},
	{
		Name:    "NeField",
		Params:  "field string",
		Call:    "schema.relate(relNe, field)",
		Args:    `"Peer"`,
		Sibling: true,
		Doc:     `NeField requires the value to differ from the sibling field of the same type.`,
	},
	{
		Name:   "Describe",
		Params: "text string",
		Call:   "schema.describe(text)",
		Args:   `"A display value"`,
		Doc: `Describe sets the human-readable description that JSONSchema renders as
"description". It does not affect validation. Use it for field and tool
descriptions.`,
	},
	{
		Name:   "Normalize",
		Params: "fn func({{.T}}) {{.T}}",
		Call:   "schema.normalize(fn)",
		Args:   "func(value {{.Type}}) {{.Type}} {\nreturn value\n}",
		Doc: `Normalize adds a custom normalizer. It runs before the presence check,
Default and every rule, in the order written among the normalizers. It
must return the value it is given or a new one, and must not modify its
argument. Normalize cannot be used on Map key schemas.`,
	},
}

// header starts the generated file with its ownership marker and imports. The
// generator formats the combined source before returning it.
const header = `// Code generated by internal/gen; DO NOT EDIT.

package validate

import (
	"context"
	"mime/multipart"
	"time"
)
`

// methodTmpl renders one chain method. The receiver is a value, so the change
// applies to a copy and the receiver stays untouched; base.go's helpers copy
// their slices before appending for the same reason.
const methodTmpl = `
{{.Doc}}
func (schema {{.Name}}{{.Use}}) {{.Method}}({{.Params}}) {{.Name}}{{.Use}} {
	schema.base = {{.Call}}

	return schema{{.Seal}}
}
`

// comment prefixes every line of doc for insertion into generated Go source.
// Lines already marked as code with a leading tab become doc code blocks, and
// empty lines stay comment lines so an example remains one doc block.
func comment(doc string) string {
	lines := strings.Split(doc, "\n")

	for index, line := range lines {
		switch {
		case line == "":
			lines[index] = "//"
		case strings.HasPrefix(line, "\t"):
			lines[index] = "//" + line
		default:
			lines[index] = "// " + line
		}
	}

	return strings.Join(lines, "\n")
}

// expand fills the role placeholders of a template fragment.
func expand(text string, current role) string {
	replacer := strings.NewReplacer(
		"{{.T}}", current.T,
		"{{.Name}}", current.Name+current.Use,
		"{{.Type}}", current.Type,
		"{{.Ctor}}", current.Ctor,
		"{{.Value}}", current.Value,
	)

	return replacer.Replace(text)
}

// example renders the usage example of one method on one role. Methods that
// refer to sibling fields appear inside a real enclosing struct, so the example
// is a valid construction program rather than pseudocode, and every example
// shows the method being documented. The snippet is formatted as Go code and
// returned as tab-indented doc lines.
func example(current role, setting method) string {
	call := setting.Name + "(" + expand(setting.Args, current) + ")"
	ctor := expand(current.Ctor, current)

	var code strings.Builder

	if current.Name == "StructSchema" {
		code.WriteString("type Name struct {\nFirst string\n}\n")
	}

	if setting.Sibling {
		code.WriteString("type Form struct {\nValue " + current.Type + "\nPeer " + current.Type + "\nEnabled bool\n}\n")
		code.WriteString("schema := validate.Struct[Form]({\n\"Value\": " + ctor + "." + call + ",\n})\n")
	} else {
		code.WriteString("schema := " + ctor + "." + call + "\n")
	}

	code.WriteString("if _, err := schema.JSONSchema(); err != nil {\npanic(err)\n}\n")

	formatted, err := format.Source([]byte("package p\n\nfunc _() {\n" + code.String() + "}\n"))

	if err != nil {
		panic(fmt.Sprintf("example for %s.%s: %v", current.Name, setting.Name, err))
	}

	body := strings.TrimSuffix(strings.TrimPrefix(string(formatted), "package p\n\nfunc _() {\n"), "}\n")
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")

	for index, line := range lines {
		lines[index] = strings.TrimPrefix(line, "\t")

		if lines[index] != "" {
			lines[index] = "\t" + lines[index]
		}
	}

	return "Example:\n\n" + strings.Join(lines, "\n")
}

// generate renders every shared method for every role in deterministic order.
// It returns formatted Go source, or the first template or formatting error,
// without writing files.
func generate() ([]byte, error) {
	tmpl, err := template.New("method").Parse(methodTmpl)

	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer

	buf.WriteString(header)

	for _, current := range roles {
		for _, setting := range methods {
			if setting.SkipDefault && current.NoDefault {
				continue
			}

			seal := ""

			if current.Seal {
				seal = ".sealed()"
			}

			data := map[string]string{
				"Doc":    comment(setting.Doc + "\n\n" + example(current, setting)),
				"Name":   current.Name,
				"Use":    current.Use,
				"Method": setting.Name,
				"Params": expand(setting.Params, current),
				"Call":   expand(setting.Call, current),
				"Seal":   seal,
			}

			if err := tmpl.Execute(&buf, data); err != nil {
				return nil, err
			}
		}
	}

	return format.Source(buf.Bytes())
}

// main writes the formatted wrapper source in the current working directory.
// Generation or write errors are reported to stderr and terminate the command
// unsuccessfully.
func main() {
	out, err := generate()

	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}

	if err := os.WriteFile("wrappers.go", out, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}
