package llm

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"slices"

	"arkoren.dev/core/internal/name"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/validate"
)

// defaultOutputRetries is how many times an agent sends validation errors
// back to the model when its final reply is invalid.
const defaultOutputRetries = 1

// Agent is an immutable definition of a model loop: instructions, tools and
// an optional output type, run with [Model.Run] or [Model.RunStream]. Out is
// the type of the final result: string for plain text, or the type that the
// [AgentOptions.Output] schema decodes the final reply into.
//
// Configure it through [NewAgent] literals, normally in a package-level
// variable. The first invalid input is kept and reported by [Agent.Err];
// [Model.Run] returns it before any I/O.
//
//	var triage = llm.NewAgent[string]("triage", {
//		Instructions: "Classify the ticket.",
//		MaxSteps:     5,
//	})
type Agent[Out any] struct {
	// name identifies the agent in telemetry and events.
	name string

	// instructions are the system instructions.
	instructions string

	// tools are the tools the model may call.
	tools []Tool

	// output validates and decodes the final reply. Nil means the reply is
	// plain text.
	output validate.Schema[Out]

	// outputSchema is the JSON Schema of output, sent to the model.
	outputSchema []byte

	// maxSteps, maxTokens, toolConcurrency and outputRetries are the
	// settings documented on the AgentOptions fields; zero means unset.
	maxSteps, maxTokens, toolConcurrency, outputRetries int

	// err is the first invalid input.
	err error
}

// AgentOptions configures [NewAgent]. Every field is optional. A later literal
// replaces the non-zero fields of an earlier one (see [options.Merge]); lists
// are replaced whole, never joined. The type is generic in the result type, so
// write the type argument of NewAgent and the literal needs no type name.
//
// Example:
//
//	var base = llm.AgentOptions[string]{
//		MaxSteps: 5,
//	}
//
//	var support = llm.NewAgent[string]("support", base, {
//		Instructions: "Answer briefly.",
//	})
type AgentOptions[Out any] struct {
	// Instructions are the system instructions. [RunOptions.Instructions] adds
	// to them for one run. The default is none.
	Instructions string

	// Tools are the tools the model may call. A tool with an error, or two
	// tools with the same name, make [Agent.Err] report it. The slice and the
	// rendered schemas of its tools are copied; schema implementations,
	// handlers and policies stay shared. The default is no tools.
	Tools []Tool

	// Output validates and decodes the final reply into Out. During a run the
	// reply is decoded with json/v2 and checked with [validate.Schema.Parse].
	// JSON decoding failures and [validate.Errors] violations are sent back as
	// correction feedback up to OutputRetries times, then the run fails with
	// [ErrInvalidOutput]. Other schema errors, including operational Check
	// errors and cancellation, end the run at once with their cause preserved
	// and no feedback. The schema renders at construction and its bytes are
	// copied, not the schema itself. A rendering error is kept for [Agent.Err].
	// Required for every Out other than exactly string; the default is plain
	// text.
	Output validate.Schema[Out]

	// MaxSteps allows this many model turns per run. Zero or less uses
	// [Options.MaxSteps]. [RunOptions.MaxSteps] overrides it for one run.
	MaxSteps int

	// MaxTokens caps the output of every turn. Zero or less uses
	// [Options.MaxTokens]. [RunOptions.MaxTokens] overrides it per run.
	MaxTokens int

	// ToolConcurrency runs at most this many of one turn's tool calls at a
	// time. Zero or less, the default, runs them all at once; 1 runs them one
	// after another in the order the model made them.
	ToolConcurrency int

	// OutputRetries sends an invalid final reply to the model up to this many
	// times. Zero uses the default, 1; a negative value never retries. Each
	// retry is another turn and counts toward the step limit. Only JSON
	// decoding failures and schema violations are correctable.
	OutputRetries int
}

// outputFeedback marks a decoding error or schema violation that the model can
// correct. Only parse creates it; arbitrary schema errors remain unmarked so
// their text cannot enter the saved conversation or provider correction requests.
// The run returns cause on exhaustion, keeping this marker inside the package.
type outputFeedback struct {
	// cause retains the correctable failure for feedback and error matching.
	cause error
}

// Error returns the correctable diagnostic without changing its text. Operational
// schema errors must never be stored in cause, because this text is model-facing.
//
//	failure := &outputFeedback{cause: errors.New("invalid JSON")}
//	fmt.Println(failure.Error())
func (feedback *outputFeedback) Error() string {
	return feedback.cause.Error()
}

// Unwrap preserves the decoding or validation cause when correction retries are
// exhausted. Callers can inspect the original failure through errors.Is/As.
//
//	cause := errors.New("invalid JSON")
//	failure := &outputFeedback{cause: cause}
//	fmt.Println(errors.Is(failure, cause))
func (feedback *outputFeedback) Unwrap() error {
	return feedback.cause
}

// NewAgent publishes an Agent called agentName from optional option literals.
// Without them it has no instructions or tools. agentName follows the naming
// rules of the async packages: 1-64 bytes of lowercase letters, digits and
// inner hyphens; a bad name is reported by [Agent.Err] wrapped in
// [ErrInvalidName].
//
// Write the type argument: it types the literal and the Output schema. The
// layers are merged in order, later non-zero fields winning (see
// [AgentOptions]). The first invalid input, in the order name, tools, output
// schema, is kept for [Agent.Err]. Owned tool containers and rendered schema
// bytes are detached on input, not arbitrary schema values.
//
// A result type other than exact string needs [AgentOptions.Output]; otherwise
// [Agent.Err] fails with [ErrInvalidRequest].
//
//	var summarizer = llm.NewAgent[string]("summarizer", {
//		Instructions: "Summarize in two sentences.",
//	})
func NewAgent[Out any](agentName string, layers ...AgentOptions[Out]) Agent[Out] {
	settings := options.Merge(layers)
	agent := Agent[Out]{
		name:            agentName,
		instructions:    settings.Instructions,
		tools:           cloneAgentTools(settings.Tools),
		output:          settings.Output,
		maxSteps:        settings.MaxSteps,
		maxTokens:       settings.MaxTokens,
		toolConcurrency: settings.ToolConcurrency,
		outputRetries:   settings.OutputRetries,
	}

	if err := name.Identifier(agentName); err != nil {
		agent.err = fmt.Errorf("%w: agent %q: %w", ErrInvalidName, agentName, err)
	}

	agent.err = cmp.Or(agent.err, agent.checkTools(), agent.renderOutput())

	return agent.publish()
}

// checkTools returns the first tool error or duplicate tool name.
func (agent Agent[Out]) checkTools() error {
	seen := make(map[string]bool, len(agent.tools))

	for _, tool := range agent.tools {
		if err := tool.Err(); err != nil {
			return err
		}

		if seen[tool.name] {
			return fmt.Errorf("%w: agent %q has two tools named %q", ErrInvalidRequest, agent.name, tool.name)
		}

		seen[tool.name] = true
	}

	return nil
}

// renderOutput stores the JSON Schema of the output schema, or returns the
// error that stops it from rendering. No output schema is not an error here:
// [Agent.Err] decides whether the result type needs one.
func (agent *Agent[Out]) renderOutput() error {
	if agent.output == nil {
		return nil
	}

	doc, err := agent.output.JSONSchema()

	if err != nil {
		return fmt.Errorf("%w: agent %q output schema: %w", ErrInvalidRequest, agent.name, err)
	}

	agent.outputSchema = slices.Clone(doc)

	return nil
}

// Name returns the identity used in telemetry and events, without validation.
//
//	fmt.Println(llm.NewAgent[string]("support").Name())
func (agent Agent[Out]) Name() string {
	return agent.name
}

// Err returns the first invalid input given to the agent or its tools, or nil:
// a bad name, a tool with an error or a duplicate tool name, an output schema
// that cannot render, or a result type other than string without an
// [AgentOptions.Output] schema. Named string types also require a schema.
// The zero Agent is invalid and reports ErrInvalidName before output checks.
//
//	if err := llm.NewAgent[string]("support").Err(); err != nil {
//		return err
//	}
func (agent Agent[Out]) Err() error {
	if agent.err != nil {
		return agent.err
	}

	if agent.name == "" {
		return fmt.Errorf("%w: agent was not built with NewAgent", ErrInvalidName)
	}

	if _, ok := any(*new(Out)).(string); agent.output == nil && !ok {
		return fmt.Errorf("%w: agent %q needs an Output schema for a result that is not a string", ErrInvalidRequest, agent.name)
	}

	return nil
}

// parse returns the decoded reply or its failure. Only JSON decoding errors and
// direct validate.Errors are marked with outputFeedback for model correction;
// operational schema errors must remain outside the saved conversation and
// provider requests. An arbitrary Check error may wrap violations, so inspecting
// its error chain would incorrectly make an operational failure correctable.
// [Agent.Err] guarantees that Out is string without an output schema.
func (agent Agent[Out]) parse(ctx context.Context, text string) (Out, error) {
	if agent.output == nil {
		return any(text).(Out), nil
	}

	var out Out

	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return out, &outputFeedback{cause: err}
	}

	out, err := agent.output.Parse(ctx, out)

	if violations, ok := any(err).(validate.Errors); ok {
		return out, &outputFeedback{cause: violations}
	}

	return out, err
}
