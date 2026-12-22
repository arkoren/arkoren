package validate_test

import (
	"context"
	"testing"

	"arkoren.dev/foundation/validate"
)

// TestBuilderNestedPointerDefaultPreparedBeforeCondition ensures explicit
// allocation defaults make their nested unconditional field defaults observable.
func TestBuilderNestedPointerDefaultPreparedBeforeCondition(t *testing.T) {
	t.Parallel()

	type profile struct {
		// Role selects the identity or condition branch under test.
		Role string
	}
	type form struct {
		// Name holds the name observed by string rules or sibling conditions.
		Name string
		// Profile provides the nested object traversed by dotted field selectors.
		Profile *profile
	}

	schema := validate.Struct[form]({
		"Name": validate.String().RequiredIf(validate.Eq("Profile.Role", "admin")),
		"Profile": validate.Ptr(validate.Struct[profile]({
			"Role": validate.String().Default("admin"),
		})).Default(profile{}),
	})

	if err := schema.Validate(context.Background(), form{}); err == nil {
		t.Fatal("nested default was not observed")
	}
}

// TestBuilderNestedPointerNormalizerRunsOnce checks the preparation/execution
// boundary does not reapply reachable nested normalization or mutate input.
func TestBuilderNestedPointerNormalizerRunsOnce(t *testing.T) {
	t.Parallel()

	type profile struct {
		// Number provides the numeric value observed by nested conditions.
		Number int
	}
	type form struct {
		// Profile provides the nested object traversed by dotted field selectors.
		Profile *profile
	}

	calls := 0

	schema := validate.Struct[form]({
		"Profile": validate.Ptr(validate.Struct[profile]({
			"Number": validate.Int().Normalize(func(value int) int {
				calls++

				return value + 1
			}),
		})),
	})

	input := form{
		Profile: &profile{
			Number: 1,
		},
	}

	value, err := schema.Parse(context.Background(), input)

	if err != nil {
		t.Fatal(err)
	}

	if calls != 1 || value.Profile.Number != 2 || input.Profile.Number != 1 {
		t.Fatalf("calls = %d, result = %+v, input = %+v", calls, value.Profile, input.Profile)
	}
}

// TestPtrCapturesPublishedSchemaPointer checks the positional attachment
// boundary, not Use. Reassigning the caller's schema variable must not replace
// the rules of an already published pointer definition or its schema export.
func TestPtrCapturesPublishedSchemaPointer(t *testing.T) {
	t.Parallel()

	inner := validate.String().Min(3)
	schema := validate.Ptr(&inner)

	inner = validate.String()
	input := "x"

	_, err := schema.Parse(context.Background(), &input)

	requireCodes(t, err, map[string][]string{"": {
		"string.min",
	}})

	encoded, err := schema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if string(encoded) != `{"minLength":3,"type":"string"}` {
		t.Fatalf("Ptr schema changed after source reassignment: %s", encoded)
	}
}

// TestPtrPreparationDetachesEmbeddedOwner covers a pointer field without any
// normalizer. Preparation still replaces its storage, so the promoted field's
// embedded owner must be copied even when its rules are otherwise read-only.
func TestPtrPreparationDetachesEmbeddedOwner(t *testing.T) {
	t.Parallel()

	// Owner promotes a pointer field through an embedded pointer.
	type Owner struct {
		// Name must be detached in the result without changing the source slot.
		Name *string
	}
	// form makes Name reachable through a caller-owned embedded allocation.
	type form struct {
		// Owner retains the source object's promoted field storage.
		*Owner
	}

	name := "Ada"
	input := form{Owner: &Owner{Name: &name}}

	schema := validate.Struct[form]({
		"Name": validate.Ptr(validate.String()),
	})

	value, err := schema.Parse(context.Background(), input)

	if err != nil {
		t.Fatal(err)
	}

	if input.Name != &name || value.Owner == input.Owner || value.Name == input.Name {
		t.Fatalf("Parse changed or shared embedded storage: input=%p/%p result=%p/%p",
			input.Owner, input.Name, value.Owner, value.Name)
	}
}

// TestPtrPointerFormPreservesPointeeNormalizer checks pointer-form schemas
// retain pointee preparation and still copy caller-owned pointer storage.
func TestPtrPointerFormPreservesPointeeNormalizer(t *testing.T) {
	t.Parallel()

	shared := validate.Ptr(validate.Int().Abs())
	schema := &shared

	input := -3

	value, err := schema.Parse(context.Background(), &input)

	if err != nil {
		t.Fatal(err)
	}

	if *value != 3 || input != -3 {
		t.Fatalf("result = %d, input = %d", *value, input)
	}
}

// TestPtrPresence verifies a pointer to a zero value is present.
func TestPtrPresence(t *testing.T) {
	t.Parallel()

	zero := 0

	schema := validate.Ptr[int](validate.Int().Min(1))

	requireCodes(t, schema.Validate(context.Background(), &zero), map[string][]string{"": {
		"number.min",
	}})

	if err := schema.Validate(context.Background(), nil); err != nil {
		t.Fatal(err)
	}

	requireCodes(t, schema.Required().Validate(context.Background(), nil), map[string][]string{"": {
		"required",
	}})
}

// TestPtrBoolFalseIsValue verifies Ptr(Bool()) accepts an explicit false.
func TestPtrBoolFalseIsValue(t *testing.T) {
	t.Parallel()

	no := false

	schema := validate.Ptr(validate.Bool().Declined()).Required()

	if err := schema.Validate(context.Background(), &no); err != nil {
		t.Fatal(err)
	}
}

// TestPtrParseClonesPointee verifies Parse never writes through the
// caller's pointer.
func TestPtrParseClonesPointee(t *testing.T) {
	t.Parallel()

	type inner struct {
		// Mode holds the mode used by default and condition checks.
		Mode string
	}

	schema := validate.Ptr[inner](validate.Struct[inner]({
		"Mode": validate.String().Default("x"),
	}))

	input := &inner{}

	got, err := schema.Parse(context.Background(), input)

	if err != nil {
		t.Fatal(err)
	}

	if input.Mode != "" || got.Mode != "x" {
		t.Fatalf("input = %+v, output = %+v", input, got)
	}
}
