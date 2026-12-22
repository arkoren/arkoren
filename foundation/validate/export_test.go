package validate_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"math"
	"regexp"
	"strings"
	"testing"
	"time"

	"arkoren.dev/foundation/validate"
)

// requireInvalidExport checks the public metadata boundary without invoking
// Parse: invalid definitions must return a domain error and no usable document.
func requireInvalidExport(t *testing.T, schema interface{ JSONSchema() ([]byte, error) }) {
	t.Helper()

	document, err := schema.JSONSchema()

	if !errors.Is(err, validate.ErrInvalidSchema) {
		t.Fatalf("JSONSchema = %s, %v; want ErrInvalidSchema", document, err)
	}

	if document != nil {
		t.Fatalf("invalid definition exported a document: %s", document)
	}
}

// TestExportRejectsRecordedInvalidSchema prevents a construction error recorded
// by a chain method from disappearing when the definition is used only as
// downstream metadata.
//
// Example:
//
//	go test -run '^TestExportRejectsRecordedInvalidSchema$' .
func TestExportRejectsRecordedInvalidSchema(t *testing.T) {
	t.Parallel()

	requireInvalidExport(t, validate.String().Min(-1))
}

// TestExportRejectsNestedInvalidSchema covers a child definition, not just
// errors on the root schema's own base state.
//
// Example:
//
//	go test -run '^TestExportRejectsNestedInvalidSchema$' .
func TestExportRejectsNestedInvalidSchema(t *testing.T) {
	t.Parallel()

	schema := validate.Slice(validate.String().Min(-1))

	requireInvalidExport(t, schema)
}

// TestExportRejectsInvalidMapKeys ensures omitted key metadata cannot conceal
// an invalid executable key definition from downstream schema consumers.
//
// Example:
//
//	go test -run '^TestExportRejectsInvalidMapKeys$' .
func TestExportRejectsInvalidMapKeys(t *testing.T) {
	t.Parallel()

	schema := validate.Map[string, int](validate.String().Trim(), nil)

	requireInvalidExport(t, schema)
}

// TestExportRejectsZeroStruct distinguishes an unconstructed struct definition
// from the valid, explicitly constructed schema with no registered fields.
//
// Example:
//
//	go test -run '^TestExportRejectsZeroStruct$' .
func TestExportRejectsZeroStruct(t *testing.T) {
	t.Parallel()

	requireInvalidExport(t, validate.StructSchema[struct{}]{})
}

// TestExportRejectsNestedZeroStruct checks zero structs through Ptr's explicit
// public Schema adapter rather than relying on direct export alone.
//
// Example:
//
//	go test -run '^TestExportRejectsNestedZeroStruct$' .
func TestExportRejectsNestedZeroStruct(t *testing.T) {
	t.Parallel()

	schema := validate.Ptr(validate.StructSchema[struct{}]{})

	requireInvalidExport(t, schema)
}

// TestExportRejectsUnboundFieldReference ensures omitted runtime-only rules
// still receive definition checks without actually executing those rules.
//
// Example:
//
//	go test -run '^TestExportRejectsUnboundFieldReference$' .
func TestExportRejectsUnboundFieldReference(t *testing.T) {
	t.Parallel()

	schema := validate.String().EqField("Name")

	requireInvalidExport(t, schema)
}

// TestExportRejectsUnboundStructRule covers object-wide rules whose standalone
// compilation failed during sealing but whose schema remains usable in a parent.
//
// Example:
//
//	go test -run '^TestExportRejectsUnboundStructRule$' .
func TestExportRejectsUnboundStructRule(t *testing.T) {
	t.Parallel()

	schema := validate.Struct[struct{}](nil).RequiredIf(validate.Eq("Enabled", true))

	requireInvalidExport(t, schema)
}

// TestExportKeepsParentBoundStructRules preserves context-sensitive object
// definitions: export checks their already bound parent plan, not each child
// as a new standalone schema with its enclosing field context removed.
//
// Example:
//
//	go test -run '^TestExportKeepsParentBoundStructRules$' .
func TestExportKeepsParentBoundStructRules(t *testing.T) {
	t.Parallel()

	type form struct {
		// Enabled is the enclosing field observed by the child object's rule.
		Enabled bool
		// Child has an object-wide condition referring to its parent.
		Child struct{}
	}

	schema := validate.Struct[form]({
		"Child": validate.Struct[struct{}](nil).RequiredIf(validate.Eq("Enabled", true)),
	})

	if _, err := schema.JSONSchema(); err != nil {
		t.Fatal(err)
	}
}

// TestExportRejectsNegativeStringLengths covers the three length keywords,
// all of which require nonnegative integer limits in JSON Schema.
//
// Example:
//
//	go test -run '^TestExportRejectsNegativeStringLengths$' .
func TestExportRejectsNegativeStringLengths(t *testing.T) {
	t.Parallel()

	requireInvalidExport(t, validate.String().Min(-1))
	requireInvalidExport(t, validate.String().Max(-1))
	requireInvalidExport(t, validate.String().Len(-1))
}

// TestExportRejectsNegativeMultiples prevents factors accepted by Go's modulo
// operations from producing the illegal JSON Schema multipleOf value -2.
//
// Example:
//
//	go test -run '^TestExportRejectsNegativeMultiples$' .
func TestExportRejectsNegativeMultiples(t *testing.T) {
	t.Parallel()

	requireInvalidExport(t, validate.Int().MultipleOf(-2))
	requireInvalidExport(t, validate.Float().MultipleOf(-0.5))
}

// TestExportKeepsOverwrittenDefinitionErrors ensures a later legal annotation
// cannot repair an earlier invalid declaration whose rule is still retained.
//
// Example:
//
//	go test -run '^TestExportKeepsOverwrittenDefinitionErrors$' .
func TestExportKeepsOverwrittenDefinitionErrors(t *testing.T) {
	t.Parallel()

	schema := validate.String().Min(-1).Min(1)

	requireInvalidExport(t, schema)

	reused := schema.Min(2)

	requireInvalidExport(t, reused)
}

// TestExportKeepsNonFiniteDefinitionErrors checks a non-JSON numeric bound
// before a later annotation would otherwise hide it from the JSON encoder.
//
// Example:
//
//	go test -run '^TestExportKeepsNonFiniteDefinitionErrors$' .
func TestExportKeepsNonFiniteDefinitionErrors(t *testing.T) {
	t.Parallel()

	schema := validate.Float().Min(math.NaN()).Min(1)

	requireInvalidExport(t, schema)
	requireInvalidExport(t, validate.Float().MultipleOf(math.Inf(1)))
}

// TestExportDefinitionDiagnosticsAggregate checks that invalid arguments are
// recorded until all construction callbacks complete, then reported together.
//
// Example:
//
//	go test -run '^TestExportDefinitionDiagnosticsAggregate$' .
func TestExportDefinitionDiagnosticsAggregate(t *testing.T) {
	t.Parallel()

	type form struct {
		// Name receives invalid string-length declarations.
		Name string
		// Count receives an invalid divisibility declaration.
		Count int
	}

	message := requirePanic(t, func() {
		validate.Struct[form]({
			"Name":    validate.String().Min(-1).Max(-2).Len(-3),
			"Count":   validate.Int().MultipleOf(-2),
			"Missing": validate.String(),
		})
	})

	for _, diagnostic := range []string{"Min(-1)", "Max(-2)", "Len(-3)", "MultipleOf(-2)", "Missing:"} {
		if !strings.Contains(message, diagnostic) {
			t.Fatalf("missing %q in aggregate report: %s", diagnostic, message)
		}
	}
}

// TestExportDoesNotExecuteValidationCallbacks separates metadata compilation
// from default verification and runtime preparation, including custom rules.
//
// Example:
//
//	go test -run '^TestExportDoesNotExecuteValidationCallbacks$' .
func TestExportDoesNotExecuteValidationCallbacks(t *testing.T) {
	t.Parallel()

	calls := 0

	schema := validate.String().Default("Ada").Normalize(func(value string) string {
		calls++

		return value
	}).Check(func(context.Context, string) error {
		calls++

		return errors.New("runtime only")
	})

	document, err := schema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if calls != 0 || string(document) != `{"default":"Ada","type":"string"}` {
		t.Fatalf("metadata executed callbacks: calls=%d, document=%s", calls, document)
	}
}

// TestExportDoesNotRecheckStructDefaults preserves the one construction-time
// default check and ensures metadata export neither repeats it nor normalizes
// the exported default annotation.
//
// Example:
//
//	go test -run '^TestExportDoesNotRecheckStructDefaults$' .
func TestExportDoesNotRecheckStructDefaults(t *testing.T) {
	t.Parallel()

	type form struct {
		// Name receives a default whose callbacks count real execution.
		Name string `json:"name"`
	}

	calls := 0

	schema := validate.Struct[form]({
		"Name": validate.String().Default(" Ada ").Normalize(func(value string) string {
			calls++

			return strings.TrimSpace(value)
		}).Check(func(context.Context, string) error {
			calls++

			return nil
		}),
	})

	before := calls

	document, err := schema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if before == 0 || calls != before {
		t.Fatalf("callback counts before=%d after=%d; export repeated default checking", before, calls)
	}

	if !strings.Contains(string(document), `"default":" Ada "`) {
		t.Fatalf("export normalized the default: %s", document)
	}
}

// TestExportForkCannotClearErrors checks that a copy extended with a valid
// setting keeps the diagnostic of the schema it was derived from, and that the
// original still reports it.
//
// Example:
//
//	go test -run '^TestExportForkCannotClearErrors$' .
func TestExportForkCannotClearErrors(t *testing.T) {
	t.Parallel()

	invalid := validate.String().Min(-1)
	fork := invalid.Min(1)

	requireInvalidExport(t, invalid)
	requireInvalidExport(t, fork)
}

// TestExportInvalidArgumentsRemainExecutionErrors checks that annotation input
// validation also rejects runtime use instead of weakening only the metadata.
//
// Example:
//
//	go test -run '^TestExportInvalidArgumentsRemainExecutionErrors$' .
func TestExportInvalidArgumentsRemainExecutionErrors(t *testing.T) {
	t.Parallel()

	schema := validate.Int().MultipleOf(-2).MultipleOf(2)

	requirePanic(t, func() {
		schema.Validate(context.Background(), 4)
	})
	requireInvalidExport(t, schema)
}

// TestExportMetadataRemainsUsableDownstream exercises legal annotations through
// the public FromJSONSchema consumer, not just a textual export comparison.
//
// Example:
//
//	go test -run '^TestExportMetadataRemainsUsableDownstream$' .
func TestExportMetadataRemainsUsableDownstream(t *testing.T) {
	t.Parallel()

	type form struct {
		// Name is constrained by its zero lower length bound and finite maximum.
		Name string `json:"name"`
		// Count accepts negative values while using a positive multiple factor.
		Count int `json:"count"`
	}

	schema := validate.Struct[form]({
		"Name":  validate.String().Min(0).Max(3),
		"Count": validate.Int().Min(-4).MultipleOf(2),
	})

	document, err := schema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	consumer, err := validate.FromJSONSchema(document)

	if err != nil {
		t.Fatal(err)
	}

	if err := consumer.Validate(context.Background(), map[string]any{"name": "Ada", "count": -4}); err != nil {
		t.Fatal(err)
	}

	if err := consumer.Validate(context.Background(), map[string]any{"name": "Ada", "count": -3}); err == nil {
		t.Fatal("exported multipleOf did not reach the downstream consumer")
	}
}

// schemaTier is a named string used in enum rendering tests. The generated
// JSON Schema must retain string values rather than Go type names.
type schemaTier string

// schemaAddress is the nested shipping object in rendering tests. Its JSON
// names differ from the Go field selectors used by registration.
type schemaAddress struct {
	// City holds a nested string whose diagnostic path uses the JSON field name.
	City string `json:"city"`
	// Zip holds the postal value constrained by the nested address schema.
	Zip string `json:"zip_code"`
}

// schemaOrder combines scalar and composite fields for nested JSON Schema
// rendering. It checks required fields, defaults and child annotations in one
// document.
type schemaOrder struct {
	// Email holds the address checked by email rules and JSON-name discovery.
	Email string `json:"email"`
	// Tier holds the named string enum used in the object schema.
	Tier schemaTier `json:"tier"`
	// Notes provides optional or conditionally constrained text.
	Notes *string `json:"notes"`
	// Tags provides slice storage for child rules and copy-isolation checks.
	Tags []string `json:"tags"`
	// Ship holds the nested address rendered under its JSON property name.
	Ship schemaAddress `json:"ship_to"`
}

// wantSchema fails unless the schema renders exactly want and the output
// parses as JSON.
func wantSchema(t *testing.T, schema interface{ JSONSchema() ([]byte, error) }, want string) {
	t.Helper()

	got, err := schema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	var parsed any

	if err := json.Unmarshal(got, &parsed); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}

	if string(got) != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

// TestJSONSchemaString checks how string constraints map to length, pattern,
// format and default keywords.
//
// Example:
//
//	go test -run "^TestJSONSchemaString$" .
func TestJSONSchemaString(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.String().Min(2).Max(8), `{"maxLength":8,"minLength":2,"type":"string"}`)
	wantSchema(t, validate.String().Len(4), `{"maxLength":4,"minLength":4,"type":"string"}`)
	wantSchema(t, validate.String().Email(), `{"format":"email","type":"string"}`)
	wantSchema(t, validate.String().URL(), `{"format":"uri","type":"string"}`)
	wantSchema(t, validate.String().UUID(), `{"format":"uuid","type":"string"}`)
	wantSchema(t, validate.String().Regex(regexp.MustCompile(`^a+$`)), `{"pattern":"^a+$","type":"string"}`)
	wantSchema(t, validate.String().Default("x"), `{"default":"x","type":"string"}`)
}

// TestJSONSchemaEnum checks enum rendering for named strings and numeric
// values.
//
// Example:
//
//	go test -run "^TestJSONSchemaEnum$" .
func TestJSONSchemaEnum(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.StringOf[schemaTier]().OneOf("free", "pro"), `{"enum":["free","pro"],"type":"string"}`)
	wantSchema(t, validate.Int().OneOf(1, 2), `{"enum":[1,2],"type":"integer"}`)
}

// TestJSONSchemaNumbers checks inclusive, exclusive and divisibility keywords
// for signed, unsigned and floating-point schemas.
//
// Example:
//
//	go test -run "^TestJSONSchemaNumbers$" .
func TestJSONSchemaNumbers(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.Int().Between(1, 5).MultipleOf(2), `{"maximum":5,"minimum":1,"multipleOf":2,"type":"integer"}`)
	wantSchema(t, validate.Int().Gt(1).Lt(9), `{"exclusiveMaximum":9,"exclusiveMinimum":1,"type":"integer"}`)
	wantSchema(t, validate.Int().Positive(), `{"exclusiveMinimum":0,"type":"integer"}`)
	wantSchema(t, validate.Uint().Max(7), `{"maximum":7,"minimum":0,"type":"integer"}`)
	wantSchema(t, validate.Float().Gte(0.5).Lte(2.5), `{"maximum":2.5,"minimum":0.5,"type":"number"}`)
}

// TestJSONSchemaNonFiniteLimitFails checks that a non-finite numeric limit
// cannot be rendered as JSON.
//
// Example:
//
//	go test -run "^TestJSONSchemaNonFiniteLimitFails$" .
func TestJSONSchemaNonFiniteLimitFails(t *testing.T) {
	t.Parallel()

	if _, err := validate.Float().Min(math.NaN()).JSONSchema(); err == nil {
		t.Fatal("NaN limit must not render")
	}
}

// TestJSONSchemaBoolTimeFile checks scalar documents for boolean intent, time
// values and uploaded files.
//
// Example:
//
//	go test -run "^TestJSONSchemaBoolTimeFile$" .
func TestJSONSchemaBoolTimeFile(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.Bool(), `{"type":"boolean"}`)
	wantSchema(t, validate.Bool().Accepted(), `{"const":true,"type":"boolean"}`)
	wantSchema(t, validate.Time().After(time.Now()), `{"format":"date-time","type":"string"}`)
	wantSchema(t, validate.File().Max(10), `{"format":"binary","type":"string"}`)
}

// TestJSONSchemaSliceMapPtr checks child documents and collection bounds
// across slices, maps and pointers.
//
// Example:
//
//	go test -run "^TestJSONSchemaSliceMapPtr$" .
func TestJSONSchemaSliceMapPtr(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.Slice(validate.Int().Min(1)).Min(1).Max(3).Unique(),
		`{"items":{"minimum":1,"type":"integer"},"maxItems":3,"minItems":1,"type":"array","uniqueItems":true}`)
	wantSchema(t, validate.Map(validate.String(), validate.Bool()).Min(1),
		`{"additionalProperties":{"type":"boolean"},"minProperties":1,"type":"object"}`)
	wantSchema(t, validate.Ptr(validate.String().Max(3)).Describe("short"),
		`{"description":"short","maxLength":3,"type":"string"}`)
}

// TestJSONSchemaDescribe checks that descriptions coexist with constraint
// annotations.
//
// Example:
//
//	go test -run "^TestJSONSchemaDescribe$" .
func TestJSONSchemaDescribe(t *testing.T) {
	t.Parallel()

	wantSchema(t, validate.String().Describe("Contact address").Email(),
		`{"description":"Contact address","format":"email","type":"string"}`)
}

// TestJSONSchemaNestedStruct checks a complete nested document with defaults,
// required fields and JSON field names.
//
// Example:
//
//	go test -run "^TestJSONSchemaNestedStruct$" .
func TestJSONSchemaNestedStruct(t *testing.T) {
	t.Parallel()

	address := validate.Struct[schemaAddress]({
		"City": validate.String().Required(),
		"Zip":  validate.String().Len(5),
	})
	order := validate.Struct[schemaOrder]({
		"Email": validate.String().Required().Email(),
		"Tier":  validate.StringOf[schemaTier]().OneOf("free", "pro").Default("free"),
		"Notes": validate.Ptr(validate.String().Max(10)),
		"Tags":  validate.Slice(validate.String()).Describe("Free-form tags"),
		"Ship":  address.Describe("Where to send it").Required(),
	})

	wantSchema(t, order, `{"properties":{`+
		`"email":{"format":"email","type":"string"},`+
		`"notes":{"maxLength":10,"type":"string"},`+
		`"ship_to":{"description":"Where to send it","properties":{`+
		`"city":{"type":"string"},"zip_code":{"maxLength":5,"minLength":5,"type":"string"}},`+
		`"required":["city"],"type":"object"},`+
		`"tags":{"description":"Free-form tags","items":{"type":"string"},"type":"array"},`+
		`"tier":{"default":"free","enum":["free","pro"],"type":"string"}},`+
		`"required":["email","ship_to"],"type":"object"}`)
}

// TestJSONSchemaSkipsInexpressibleRules checks that runtime-only Check
// callbacks do not change the rendered constraint document.
//
// Example:
//
//	go test -run "^TestJSONSchemaSkipsInexpressibleRules$" .
func TestJSONSchemaSkipsInexpressibleRules(t *testing.T) {
	t.Parallel()

	plain := validate.String().Min(2)
	custom := plain.Check(func(context.Context, string) error {
		return nil
	})

	a, _ := plain.JSONSchema()
	b, _ := custom.JSONSchema()

	if string(a) != string(b) {
		t.Fatalf("Check changed the schema: %s vs %s", a, b)
	}
}

// TestJSONSchemaMissingElementSchemaFails checks invalid-schema reporting for
// an unconstructed composite schema.
//
// Example:
//
//	go test -run "^TestJSONSchemaMissingElementSchemaFails$" .
func TestJSONSchemaMissingElementSchemaFails(t *testing.T) {
	t.Parallel()

	_, err := (validate.SliceSchema[string]{}).JSONSchema()

	if !errors.Is(err, validate.ErrInvalidSchema) {
		t.Fatalf("got %v, want ErrInvalidSchema", err)
	}
}
