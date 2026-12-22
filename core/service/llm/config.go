package llm

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/service/telemetry"
)

// Config reports the settings of a [Model] or an [Embedder]. It is not a
// constructor input. Fields belonging to the other role remain zero.
// Service pointers are shared; changing the returned record changes no facade.
//
//	config := llm.New(driver, "gpt-5.2").Config()
//	fmt.Println(config.MaxTokens)
type Config struct {
	// Telemetry receives the spans and metrics of every call. Nil uses
	// [telemetry.Default], resolved each time a call runs, so calling
	// [telemetry.SetDefault] after [New] still takes effect.
	//
	//	service := model.Config().Telemetry
	Telemetry *telemetry.Telemetry

	// Events receives [ResponseGenerated], [ResponseFailed],
	// [EmbeddingsGenerated], [EmbeddingsFailed], [AgentCompleted],
	// [AgentFailed], [ToolInvoked] and [ToolFailed]. Nil, the default,
	// publishes nothing.
	//
	//	bus := model.Config().Events
	Events *event.Bus

	// Provider names the vendor in the gen_ai.provider.name telemetry
	// attribute, such as "openai". Empty reports "_OTHER".
	//
	//	provider := model.Config().Provider
	Provider string

	// MaxTokens is the output cap of a [Model] for requests that set none.
	// Zero leaves the vendor's default.
	//
	//	limit := model.Config().MaxTokens
	MaxTokens int

	// MaxSteps is the most model turns one [Model.Run] may take for agents
	// and runs that set none. Zero or less uses 10.
	//
	//	limit := model.Config().MaxSteps
	MaxSteps int

	// Dimensions is the vector size of an [Embedder]. Zero uses the vendor's
	// default.
	//
	//	size := embedder.Config().Dimensions
	Dimensions int

	// Purpose is what an [Embedder]'s vectors are for. Empty input selects
	// [PurposeUnspecified], leaving the choice to the vendor.
	//
	//	purpose := embedder.Config().Purpose
	Purpose Purpose
}

// Options configures [New]. Every field is optional. A later literal replaces
// the non-zero fields of an earlier one (see [options.Merge]).
//
// Example:
//
//	model := llm.New(driver, "gpt-5.2", {
//		MaxTokens: 4096,
//		Provider:  "openai",
//	})
type Options struct {
	// Telemetry receives the spans and metrics of every call. Nil, the default,
	// follows [telemetry.Default] on each operation, including after
	// construction.
	Telemetry *telemetry.Telemetry

	// Events receives the model and agent outcome events. Nil, the default,
	// publishes nothing; it never disables execution.
	Events *event.Bus

	// Provider labels model telemetry, not routing. Empty, the default,
	// reports "_OTHER".
	Provider string

	// MaxTokens is the fallback output cap for requests that set none. Zero,
	// the default, leaves the vendor default; a negative cap fails request
	// validation at use. Request, run and agent caps win.
	MaxTokens int

	// MaxSteps is the fallback turn limit of an agent run. Zero or less uses
	// ten; agent and per-run positive limits take precedence.
	MaxSteps int
}

// EmbedderOptions configures [NewEmbedder]. Every field is optional. A later
// literal replaces the non-zero fields of an earlier one (see
// [options.Merge]).
//
// Example:
//
//	embedder := llm.NewEmbedder(driver, "text-embedding-3-small", {
//		Dimensions: 1536,
//		Purpose:    llm.PurposeQuery,
//	})
type EmbedderOptions struct {
	// Telemetry receives the spans and metrics of every call. Nil, the default,
	// follows [telemetry.Default] on each operation, including after
	// construction.
	Telemetry *telemetry.Telemetry

	// Events receives the embedding outcome events. Nil, the default, publishes
	// nothing.
	Events *event.Bus

	// Provider labels embedding telemetry, not routing. Empty, the default,
	// reports "_OTHER".
	Provider string

	// Dimensions is the requested vector size. Zero, the default, uses the
	// vendor default; negative values fail at Embed, before driver I/O.
	Dimensions int

	// Purpose is the embedding use case. Empty, the default, selects
	// [PurposeUnspecified], which delegates the choice to the vendor; other
	// values are passed to the driver unchanged.
	Purpose Purpose
}
