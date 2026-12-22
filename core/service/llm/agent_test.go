package llm_test

import (
	"errors"
	"testing"

	"arkoren.dev/core/service/llm"
	"arkoren.dev/core/service/llm/llmtest"
	"arkoren.dev/foundation/validate"
)

// TestRunRejectsZeroAgent prevents an unnamed definition from consuming a
// model reply even when its exact string output would otherwise be valid.
func TestRunRejectsZeroAgent(t *testing.T) {
	t.Parallel()

	fake := llmtest.New()
	fake.Reply("must not be requested")
	var agent llm.Agent[string]

	_, err := llm.New(fake, "model").Run(t.Context(), agent, []llm.Message{llm.UserText("Help.")})

	if !errors.Is(err, llm.ErrInvalidName) {
		t.Fatalf("zero agent accepted: %v", err)
	}

	if len(fake.Generated()) != 0 {
		t.Fatal("invalid agent reached the model")
	}
}

// TestAgentDefinitionErrors checks invalid identities, tools, and output schemas.
// Declaration errors must be observable before an agent is run.
func TestAgentDefinitionErrors(t *testing.T) {
	t.Parallel()

	if err := llm.NewAgent[string]("Bad Name").Err(); !errors.Is(err, llm.ErrInvalidName) {
		t.Fatalf("bad agent name: %v", err)
	}

	if err := llm.NewAgent[ticket]("triage").Err(); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("non-string output without schema: %v", err)
	}

	if err := llm.NewAgent[ticket]("triage", {
		Output: ticketSchema,
	}).Err(); err != nil {
		t.Fatalf("with schema: %v", err)
	}

	if err := llm.NewAgent[string]("a", {
		Tools: []llm.Tool{
			echoTool("x"),
			echoTool("x"),
		},
	}).Err(); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("duplicate tool: %v", err)
	}

	if err := llm.NewAgent[string]("a", {
		Tools: []llm.Tool{
			echoTool("Bad Tool"),
		},
	}).Err(); !errors.Is(err, llm.ErrInvalidName) {
		t.Fatalf("bad tool name: %v", err)
	}

	if err := llm.NewTool[orderArgs, string]("x", nil).Err(); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("nil function: %v", err)
	}

	if err := (llm.Tool{}).Err(); err == nil {
		t.Fatal("zero Tool has no error")
	}
}

// TestAgentPublicationDetachesInputs verifies that editing the tool slice or
// the options literal after construction cannot change the published agent.
func TestAgentPublicationDetachesInputs(t *testing.T) {
	t.Parallel()

	tools := []llm.Tool{echoTool("lookup")}
	options := llm.AgentOptions[string]{
		Instructions: "original",
		MaxTokens:    123,
		Tools:        tools,
	}
	base := llm.NewAgent[string]("a", options)

	tools[0] = echoTool("replaced-input")
	options.Instructions = "changed"
	options.MaxTokens = 7
	options.Tools = []llm.Tool{echoTool("changed")}

	fake := llmtest.New()
	fake.Reply("hi")

	if _, err := llm.New(fake, "m").Run(t.Context(), base, userHistory()); err != nil {
		t.Fatal(err)
	}

	request := fake.Generated()[0]

	if request.Instructions != "original" || len(request.Tools) != 1 || request.Tools[0].Name != "lookup" {
		t.Fatalf("request = %+v, want the published snapshot", request)
	}

	if request.MaxTokens != 123 {
		t.Fatalf("max tokens = %d, want published limit", request.MaxTokens)
	}
}

// TestAgentLayersMergeLaterWins verifies that a later literal replaces the
// non-zero fields of an earlier one, including a required output supplied only
// by the final layer.
func TestAgentLayersMergeLaterWins(t *testing.T) {
	t.Parallel()

	agent := llm.NewAgent[ticket]("triage", {
		Instructions: "first",
		MaxTokens:    50,
	}, {
		Instructions: "last",
		Output:       ticketSchema,
	})

	if agent.Err() != nil || agent.Name() != "triage" {
		t.Fatalf("name = %q, error = %v", agent.Name(), agent.Err())
	}

	fake := llmtest.New()
	fake.Reply(`{"priority":"high"}`)

	if _, err := llm.New(fake, "m").Run(t.Context(), agent, userHistory()); err != nil {
		t.Fatal(err)
	}

	request := fake.Generated()[0]

	if request.Instructions != "last" || request.MaxTokens != 50 {
		t.Fatalf("request = %+v, want the later instructions and the earlier cap", request)
	}
}

// TestAgentToolsReplace verifies later literals replace complete tool lists
// instead of appending.
func TestAgentToolsReplace(t *testing.T) {
	t.Parallel()

	agent := llm.NewAgent[string]("support", {
		Tools: []llm.Tool{
			echoTool("old"),
		},
	}, {
		Tools: []llm.Tool{
			echoTool("new"),
		},
	})

	fake := llmtest.New()
	fake.Reply("done")

	if _, err := llm.New(fake, "m").Run(t.Context(), agent, userHistory()); err != nil {
		t.Fatal(err)
	}

	tools := fake.Generated()[0].Tools

	if len(tools) != 1 || tools[0].Name != "new" {
		t.Fatalf("tools = %+v", tools)
	}
}

// TestAgentEmptyToolsKeepEarlierList checks that an empty list is unset, as in
// every options literal: it neither replaces nor clears an earlier list.
func TestAgentEmptyToolsKeepEarlierList(t *testing.T) {
	t.Parallel()

	agent := llm.NewAgent[string]("support", {
		Tools: []llm.Tool{
			echoTool("old"),
		},
	}, {
		Tools: []llm.Tool{},
	})

	fake := llmtest.New()
	fake.Reply("done")

	if _, err := llm.New(fake, "m").Run(t.Context(), agent, userHistory()); err != nil {
		t.Fatal(err)
	}

	if len(fake.Generated()[0].Tools) != 1 {
		t.Fatal("empty list replaced the earlier tools")
	}
}

// TestAgentDuplicateErrorBlocksIO checks that an invalid tool registration is
// reported before any I/O, in either execution path.
func TestAgentDuplicateErrorBlocksIO(t *testing.T) {
	t.Parallel()

	agent := llm.NewAgent[string]("support", {
		Tools: []llm.Tool{
			echoTool("same"),
			echoTool("same"),
		},
	})

	fake := llmtest.New()
	model := llm.New(fake, "m")

	if _, err := model.Run(t.Context(), agent, userHistory()); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("Run error = %v", err)
	}

	for _, err := range model.RunStream(t.Context(), agent, userHistory()) {
		if !errors.Is(err, llm.ErrInvalidRequest) {
			t.Fatalf("RunStream error = %v", err)
		}
	}

	if len(fake.Generated()) != 0 {
		t.Fatal("invalid agent reached driver")
	}
}

// TestAgentErrorPrecedence checks that the name error wins over a tool error,
// and a tool error over an output schema error.
func TestAgentErrorPrecedence(t *testing.T) {
	t.Parallel()

	badTools := []llm.Tool{
		echoTool("Bad Tool"),
	}
	unrenderable := validate.SliceSchema[string]{}

	err := llm.NewAgent[[]string]("Bad Name", {
		Tools:  badTools,
		Output: unrenderable,
	}).Err()

	if !errors.Is(err, llm.ErrInvalidName) || errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("name error = %v", err)
	}

	err = llm.NewAgent[[]string]("summary", {
		Tools:  badTools,
		Output: unrenderable,
	}).Err()

	if !errors.Is(err, llm.ErrInvalidName) {
		t.Fatalf("tool error = %v, want the tool's own sentinel", err)
	}
}

// TestAgentOutputRenderError uses an uninitialized slice schema to prove
// rendering errors are captured during construction, not deferred to a run.
func TestAgentOutputRenderError(t *testing.T) {
	t.Parallel()

	agent := llm.NewAgent[[]string]("summary", {
		Output: validate.SliceSchema[string]{},
	})

	if !errors.Is(agent.Err(), llm.ErrInvalidRequest) {
		t.Fatalf("error = %v", agent.Err())
	}
}

// TestAgentNamedStringRequiresOutput preserves the exact-string assertion;
// a type whose underlying type is string is not a plain-text result type.
func TestAgentNamedStringRequiresOutput(t *testing.T) {
	t.Parallel()

	type summary string

	if err := llm.NewAgent[summary]("summary").Err(); !errors.Is(err, llm.ErrInvalidRequest) {
		t.Fatalf("named string error = %v", err)
	}
}

// TestAgentPublicationDetachesOutput checks both parsing and the advertised
// JSON Schema stay those of the schema given at construction.
func TestAgentPublicationDetachesOutput(t *testing.T) {
	t.Parallel()

	options := llm.AgentOptions[ticket]{
		Output: ticketSchema,
	}
	agent := llm.NewAgent[ticket]("triage", options)
	options.Output = validate.Struct[ticket]({
		"Priority": validate.String().OneOf("changed"),
	})

	fake := llmtest.New()
	fake.Reply(`{"priority":"high"}`)

	result, err := llm.New(fake, "m").Run(t.Context(), agent, userHistory())

	if err != nil {
		t.Fatal(err)
	}

	want, err := ticketSchema.JSONSchema()

	if err != nil {
		t.Fatal(err)
	}

	if result.Output.Priority != "high" || string(fake.Generated()[0].Output) != string(want) {
		t.Fatal("editing the literal changed the published output")
	}
}

// TestAgentSharedOptionsServeSeveralAgents checks that one literal can be the
// shared base of several agents, each with its own name.
func TestAgentSharedOptionsServeSeveralAgents(t *testing.T) {
	t.Parallel()

	policy := llm.AgentOptions[string]{
		Instructions: "shared policy",
	}
	first := llm.NewAgent[string]("first", policy)
	second := llm.NewAgent[string]("second", policy)

	if first.Name() != "first" || second.Name() != "second" {
		t.Fatal("constructors shared an identity")
	}

	fake := llmtest.New()
	fake.Reply("done")

	if _, err := llm.New(fake, "m").Run(t.Context(), second, userHistory()); err != nil {
		t.Fatal(err)
	}

	if fake.Generated()[0].Instructions != "shared policy" {
		t.Fatal("shared options not applied")
	}
}
