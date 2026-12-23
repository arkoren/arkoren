package llm_test

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"strings"
	"testing"

	"arkoren.dev/core/mcp"
	"arkoren.dev/core/service/llm"
	"arkoren.dev/core/service/llm/llmtest"
	"arkoren.dev/foundation/validate"
)

// ExampleNewTool_sharedWithMCP backs an MCP tool and an LLM tool with one
// handler, one input schema and one availability policy. The option names are
// the same in both packages, so only the protocol-specific fields differ.
func ExampleNewTool_sharedWithMCP() {
	type Lookup struct {
		// Number identifies the order to find.
		Number string `json:"number"`
	}
	type Order struct {
		// Summary describes the order that was found.
		Summary string `json:"summary"`
	}

	input := validate.Struct[Lookup]({
		"Number": validate.String().Required().Describe("Order number"),
	})
	find := func(_ context.Context, in Lookup) (Order, error) {
		return Order{Summary: "order " + in.Number}, nil
	}
	canLookup := func(context.Context) (bool, error) {
		return true, nil
	}

	protocolTool := mcp.NewTool("orders.get", find, {
		Description: "One order with its current status.",
		Input:       input,
		Available:   canLookup,
		ReadOnly:    true,
	})
	modelTool := llm.NewTool("orders-get", find, {
		Description: "One order with its current status.",
		Input:       input,
		Available:   canLookup,
	})

	result, err := protocolTool.Call(context.Background(), jsontext.Value(`{"number":"A-42"}`))

	if err != nil {
		panic(err)
	}

	fake := llmtest.New()
	fake.ReplyToolCall("orders-get", `{"number":"A-42"}`)
	fake.Reply("done")
	agent := llm.NewAgent[string]("support", {
		Tools: []llm.Tool{
			modelTool,
		},
	})

	run, err := llm.New(fake, "model").Run(context.Background(), agent, []llm.Message{llm.UserText("Find A-42.")})

	if err != nil {
		panic(err)
	}

	advertised := fake.Generated()[0].Tools[0].InputSchema

	fmt.Println(string(result))
	fmt.Println(string(advertised) == string(protocolTool.Describe().InputSchema))
	fmt.Println(run.Messages[2].Parts[0].(llm.ToolResult).Content)
	// Output:
	// {"summary":"order A-42"}
	// true
	// {"summary":"order A-42"}
}

// TestToolInfersInputSchemaFromHandlerType checks that without Input the
// schema sent to the model is inferred from the handler's Go input type.
func TestToolInfersInputSchemaFromHandlerType(t *testing.T) {
	t.Parallel()

	tool := llm.NewTool("lookup", func(_ context.Context, in orderArgs) (string, error) {
		return "order " + in.Number, nil
	})

	if err := tool.Err(); err != nil {
		t.Fatal(err)
	}

	fake := llmtest.New()
	fake.ReplyToolCall("lookup", `{"number":"abc"}`)
	fake.Reply("done")

	result, err := llm.New(fake, "m").Run(t.Context(), llm.NewAgent[string]("a", {
		Tools: []llm.Tool{
			tool,
		},
	}), userHistory())

	if err != nil {
		t.Fatal(err)
	}

	if schema := fake.Generated()[0].Tools[0].InputSchema; !strings.Contains(string(schema), `"number"`) {
		t.Fatalf("inferred schema = %s", schema)
	}

	if got := toolResults(t, result.Messages[:3])[0].Content; got != "order abc" {
		t.Fatalf("content = %q", got)
	}
}

// TestRunToolErrorTextReachesModelOnlyThroughToolError protects internal failures.
// Only explicitly model-safe error text may be returned in tool results.
func TestRunToolErrorTextReachesModelOnlyThroughToolError(t *testing.T) {
	t.Parallel()

	visible := llm.NewTool("visible", func(context.Context, orderArgs) (string, error) {
		return "", errors.New("wrapped: " + llm.ToolError("no such order").Error() + " select * from orders")
	}, {
		Description: "x",
		Input:       orderSchema,
	})

	wrapped := llm.NewTool("wrapped", func(context.Context, orderArgs) (string, error) {
		return "", errors.Join(errors.New("db at 10.0.0.7 down"), llm.ToolError("try again later"))
	}, {
		Description: "x",
		Input:       orderSchema,
	})

	hidden := llm.NewTool("hidden", func(context.Context, orderArgs) (string, error) {
		return "", errors.New("db at 10.0.0.7 down")
	}, {
		Description: "x",
		Input:       orderSchema,
	})

	fake := llmtest.New()
	fake.ReplyParts(call("1", "visible", `{"number":"A-42"}`), call("2", "wrapped", `{"number":"A-42"}`), call("3", "hidden", `{"number":"A-42"}`))
	fake.Reply("done")

	result, err := llm.New(fake, "m").Run(t.Context(), llm.NewAgent[string]("a", {
		Tools: []llm.Tool{
			visible,
			wrapped,
			hidden,
		},
	}), userHistory())

	if err != nil {
		t.Fatal(err)
	}

	results := toolResults(t, result.Messages[:3])

	if len(results) != 3 {
		t.Fatalf("results = %+v", results)
	}

	if results[1].Content != "try again later" || !results[1].IsError {
		t.Fatalf("ToolError result = %+v", results[1])
	}

	if results[2].Content != "the tool failed" || !results[2].IsError {
		t.Fatalf("generic result = %+v", results[2])
	}

	if strings.Contains(results[0].Content, "orders") && results[0].Content != "the tool failed" {
		t.Fatalf("a plain error leaked: %q", results[0].Content)
	}
}

// TestRunEncodesNonStringToolResultsAsJSON checks typed tool result encoding.
// Structured return values must reach the next model turn as JSON text.
func TestRunEncodesNonStringToolResultsAsJSON(t *testing.T) {
	t.Parallel()

	tool := llm.NewTool("lookup", func(_ context.Context, in orderArgs) (ticket, error) {
		return ticket{Priority: in.Number}, nil
	}, {
		Description: "x",
		Input:       orderSchema,
	})

	fake := llmtest.New()
	fake.ReplyToolCall("lookup", `{"number":"abc"}`)
	fake.Reply("done")

	result, err := llm.New(fake, "m").Run(t.Context(), llm.NewAgent[string]("a", {
		Tools: []llm.Tool{
			tool,
		},
	}), userHistory())

	if err != nil {
		t.Fatal(err)
	}

	if got := toolResults(t, result.Messages[:3])[0].Content; got != `{"priority":"abc"}` {
		t.Fatalf("content = %q", got)
	}
}

// TestToolRejectsNilSchemaPointer verifies a typed nil input schema is a kept
// error rather than a construction panic.
func TestToolRejectsNilSchemaPointer(t *testing.T) {
	t.Parallel()

	var schema *validate.StructSchema[struct{}]

	nilSchema := func(context.Context, struct{}) (string, error) {
		return "", nil
	}

	tool := llm.NewTool("nil-schema", nilSchema, {
		Input: schema,
	})

	if err := tool.Err(); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("Err() = %v, want ErrInvalidRequest", err)
	}
}
