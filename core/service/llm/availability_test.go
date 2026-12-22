package llm

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"arkoren.dev/foundation/validate"
)

// observedSchema exposes rendering and parsing boundaries without replacing the
// real schema implementation. Counters belong to the test and are synchronous.
type observedSchema struct {
	// Schema supplies the sealed implementation and normal validation behavior.
	validate.Schema[struct{}]
	// renders counts JSONSchema calls to detect repeated normalization.
	renders *int
	// parses counts Parse calls before the typed handler.
	parses *int
	// failure injects a schema-rendering failure at construction.
	failure error
}

// JSONSchema counts rendering and returns the injected failure, if any.
// Example: document, err := schema.JSONSchema(); _ = document; _ = err
func (schema observedSchema) JSONSchema() ([]byte, error) {
	*schema.renders++

	if schema.failure != nil {
		return nil, schema.failure
	}

	return schema.Schema.JSONSchema()
}

// Parse counts validation calls and delegates defaults and checking unchanged.
// Example: value, err := schema.Parse(ctx, struct{}{}); _ = value; _ = err
func (schema observedSchema) Parse(ctx context.Context, in struct{}) (struct{}, error) {
	*schema.parses++

	return schema.Schema.Parse(ctx, in)
}

// TestToolAvailabilityDefaultsAndSharedCaptures verifies no policy means allow
// and explicit policies are uncached.
func TestToolAvailabilityDefaultsAndSharedCaptures(t *testing.T) {
	t.Parallel()

	plain := NewTool("plain", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Description: "Plain.",
		Input:       validate.Infer[struct{}](),
	})

	if offered, err := plain.Available(t.Context()); !offered || err != nil {
		t.Fatalf("default = %v, %v", offered, err)
	}

	allowed, calls := false, 0
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Available: func(context.Context) (bool, error) {
			calls++

			return allowed, nil
		},
	})

	if offered, err := tool.Available(t.Context()); offered || err != nil {
		t.Fatalf("denied = %v, %v", offered, err)
	}

	allowed = true

	if offered, err := tool.Available(t.Context()); !offered || err != nil {
		t.Fatalf("allowed = %v, %v", offered, err)
	}

	if calls != 2 || tool.Err() != nil {
		t.Fatalf("calls = %d, err = %v", calls, tool.Err())
	}
}

// TestToolAvailabilityLaterLayerWins checks that a later literal replaces the
// policy of an earlier one, and that no policy runs at construction.
func TestToolAvailabilityLaterLayerWins(t *testing.T) {
	t.Parallel()

	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Available: func(context.Context) (bool, error) { panic("replaced") },
	}, {
		Available: func(context.Context) (bool, error) { return true, nil },
	})

	if offered, err := tool.Available(t.Context()); !offered || err != nil {
		t.Fatalf("available = %v, %v", offered, err)
	}
}

// TestToolAvailabilityInvalidNameKeepsFirstError preserves positional error
// precedence: the name error wins over everything else about the declaration.
func TestToolAvailabilityInvalidNameKeepsFirstError(t *testing.T) {
	t.Parallel()

	tool := NewTool[struct{}, string]("INVALID", nil, {
		Input: validate.Infer[string](),
	})

	if !errors.Is(tool.Err(), ErrInvalidName) {
		t.Fatalf("error = %v", tool.Err())
	}

	if _, err := tool.Available(t.Context()); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("available error = %v", err)
	}
}

// TestToolAvailabilityWrongSchemaTypeNamesBothTypes checks that an input schema
// of another type is a kept declaration error naming the tool, the field and
// both types.
func TestToolAvailabilityWrongSchemaTypeNamesBothTypes(t *testing.T) {
	t.Parallel()

	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Input: validate.Infer[string](),
	})

	if !errors.Is(tool.Err(), ErrInvalidRequest) {
		t.Fatalf("error = %v", tool.Err())
	}

	for _, part := range []string{`"guarded"`, "Input", "validate.InferSchema[string]", "struct {}"} {
		if !strings.Contains(tool.Err().Error(), part) {
			t.Fatalf("%q missing from %v", part, tool.Err())
		}
	}
}

// TestToolAvailabilityMissingHandlerSkipsRendering checks nil handlers keep
// their positional error without invoking schema rendering.
func TestToolAvailabilityMissingHandlerSkipsRendering(t *testing.T) {
	t.Parallel()

	renders, parses := 0, 0
	schema := observedSchema{Schema: validate.Infer[struct{}](), renders: &renders, parses: &parses}
	tool := NewTool[struct{}, string]("guarded", nil, {
		Input: schema,
	})

	if !errors.Is(tool.Err(), ErrInvalidRequest) || !strings.Contains(tool.Err().Error(), "needs a function") {
		t.Fatalf("error = %v", tool.Err())
	}

	if renders != 0 {
		t.Fatalf("renders = %d", renders)
	}
}

// TestToolAvailabilityCanceledBeforePolicy avoids invoking application policy
// when the calling context is already canceled.
func TestToolAvailabilityCanceledBeforePolicy(t *testing.T) {
	t.Parallel()

	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { panic("handler") }, {
		Description: "Guarded.",
		Input:       validate.Infer[struct{}](),
		Available:   func(context.Context) (bool, error) { panic("policy") },
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := tool.Available(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v", err)
	}

	if _, err := tool.call(ctx, []byte(`invalid`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("call error = %v", err)
	}
}

// TestToolAvailabilityCancellationAfterPolicy prevents decode and execution
// when a successful policy cancels its calling context before returning.
func TestToolAvailabilityCancellationAfterPolicy(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)

	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { panic("handler") }, {
		Description: "Guarded.",
		Input:       validate.Infer[struct{}](),
		Available:   func(context.Context) (bool, error) { cancel(); return true, nil },
	})

	if _, err := tool.call(ctx, []byte(`invalid`)); !errors.Is(err, context.Canceled) {
		t.Fatalf("call error = %v", err)
	}
}

// TestToolAvailabilityDirectCallDeniesBeforeParse verifies the private executor
// cannot bypass capability policy even with malformed JSON.
func TestToolAvailabilityDirectCallDeniesBeforeParse(t *testing.T) {
	t.Parallel()

	renders, parses, policies := 0, 0, 0
	schema := observedSchema{Schema: validate.Infer[struct{}](), renders: &renders, parses: &parses}
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { panic("handler") }, {
		Description: "Guarded.",
		Input:       schema,
		Available:   func(context.Context) (bool, error) { policies++; return false, nil },
	})

	if _, err := tool.call(t.Context(), []byte(`invalid`)); !errors.Is(err, ErrToolUnavailable) {
		t.Fatalf("error = %v", err)
	}

	if renders != 1 || parses != 0 || policies != 1 {
		t.Fatalf("renders = %d, parses = %d, policies = %d", renders, parses, policies)
	}
}

// TestToolAvailabilityDirectCallParsesOnce confirms the guard does not duplicate
// schema normalization, parsing, or handler execution on the allowed path.
func TestToolAvailabilityDirectCallParsesOnce(t *testing.T) {
	t.Parallel()

	renders, parses, handlers, policies := 0, 0, 0, 0
	schema := observedSchema{Schema: validate.Infer[struct{}](), renders: &renders, parses: &parses}
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { handlers++; return "ok", nil }, {
		Description: "Guarded.",
		Input:       schema,
		Available:   func(context.Context) (bool, error) { policies++; return true, nil },
	})

	if renders != 1 {
		t.Fatalf("render timing = %d", renders)
	}

	if text, err := tool.call(t.Context(), nil); text != "ok" || err != nil {
		t.Fatalf("call = %q, %v", text, err)
	}

	if !reflect.DeepEqual([]int{renders, parses, handlers, policies}, []int{1, 1, 1, 1}) {
		t.Fatalf("counts = %d, %d, %d, %d", renders, parses, handlers, policies)
	}
}

// TestToolAvailabilityFailureIsPrivate preserves nested causes for the caller
// without allowing a policy-wrapped ToolError to become model-facing content.
func TestToolAvailabilityFailureIsPrivate(t *testing.T) {
	t.Parallel()

	cause := fmt.Errorf("private policy: %w", ToolError("secret"))
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { panic("handler") }, {
		Description: "Guarded.",
		Input:       validate.Infer[struct{}](),
		Available:   func(context.Context) (bool, error) { return false, cause },
	})

	_, err := tool.call(t.Context(), []byte(`invalid`))

	if !errors.Is(err, cause) || !errors.Is(err, ErrToolAvailability) {
		t.Fatalf("cause lost: %v", err)
	}

	var visible toolError

	if !errors.As(err, &visible) || !errors.Is(err, ErrPermanent) {
		t.Fatalf("classification lost: %v", err)
	}

	if modelText(err) != genericToolFailure {
		t.Fatalf("leaked: %s", modelText(err))
	}
}

// TestToolSchemaRenderFailureIsKept preserves rendering errors without
// retrying the schema.
func TestToolSchemaRenderFailureIsKept(t *testing.T) {
	t.Parallel()

	renders, parses := 0, 0
	cause := errors.New("cannot render")
	schema := observedSchema{Schema: validate.Infer[struct{}](), renders: &renders, parses: &parses, failure: cause}
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Input: schema,
	})

	if !errors.Is(tool.Err(), cause) || renders != 1 {
		t.Fatalf("error = %v, renders = %d", tool.Err(), renders)
	}
}

// TestToolPublicationOwnsSchema mutates borrowed rendering after construction
// and before an agent is built from the tool.
func TestToolPublicationOwnsSchema(t *testing.T) {
	t.Parallel()

	document := []byte(`{"type":"object"}`)
	tool := NewTool("guarded", func(context.Context, struct{}) (string, error) { return "ok", nil }, {
		Input: borrowedSchema[struct{}]{
			Schema: validate.Infer[struct{}](), document: document,
		},
	})

	document[1] = '!'
	agent := NewAgent[string]("agent", {
		Tools: []Tool{
			tool,
		},
	})

	if string(agent.tools[0].schema) != `{"type":"object"}` {
		t.Fatalf("schema = %s", agent.tools[0].schema)
	}
}
