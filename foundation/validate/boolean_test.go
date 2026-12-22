package validate_test

import (
	"context"
	"testing"

	"arkoren.dev/foundation/validate"
)

// TestBoolRules verifies Accepted and Declined.
func TestBoolRules(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	if err := validate.Bool().Accepted().Validate(ctx, true); err != nil {
		t.Fatal(err)
	}

	requireCodes(t, validate.Bool().Accepted().Validate(ctx, false), map[string][]string{"": {
		"bool.accepted",
	}})

	if err := validate.Bool().Declined().Validate(ctx, false); err != nil {
		t.Fatal(err)
	}

	requireCodes(t, validate.Bool().Declined().Validate(ctx, true), map[string][]string{"": {
		"bool.declined",
	}})
	requireCodes(t, validate.Bool().Required().Validate(ctx, false), map[string][]string{"": {
		"required",
	}})
}

// TestBoolNamedType verifies Bool preserves a named boolean type.
func TestBoolNamedType(t *testing.T) {
	t.Parallel()

	requireCodes(t, validate.BoolOf[flag]().Declined().Validate(context.Background(), true),
		map[string][]string{"": {
			"bool.declined",
		}})
}
