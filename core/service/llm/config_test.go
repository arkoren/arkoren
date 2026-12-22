package llm_test

import (
	"reflect"
	"testing"

	"arkoren.dev/core/event"
	"arkoren.dev/core/service/llm"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestModelConstructionKeepsDynamicDefaultTelemetry changes the process
// default after construction and again after the first instrumented operation.
func TestModelConstructionKeepsDynamicDefaultTelemetry(t *testing.T) {
	previous := telemetry.Default()
	t.Cleanup(func() {
		telemetry.SetDefault(previous)
	})

	model := llm.New(newStub(), "gpt-5.2", {
		Telemetry: nil,
	})

	first := telemetrytest.New()
	telemetry.SetDefault(first.Telemetry(t))

	if _, err := model.Generate(t.Context(), userRequest("first")); err != nil {
		t.Fatal(err)
	}

	second := telemetrytest.New()
	telemetry.SetDefault(second.Telemetry(t))

	if _, err := model.Generate(t.Context(), userRequest("second")); err != nil {
		t.Fatal(err)
	}

	first.AssertSpan(t, "chat gpt-5.2")
	second.AssertSpan(t, "chat gpt-5.2")
}

// TestEmbedderConstructionKeepsDynamicDefaultTelemetry verifies that changing
// the default after construction and between calls changes the recording store.
func TestEmbedderConstructionKeepsDynamicDefaultTelemetry(t *testing.T) {
	previous := telemetry.Default()
	t.Cleanup(func() {
		telemetry.SetDefault(previous)
	})

	driver := newStub()
	driver.vectors = [][]float32{[]float32{1, 2}}
	embedder := llm.NewEmbedder(driver, "embed-1", {
		Telemetry: nil,
	})

	first := telemetrytest.New()
	telemetry.SetDefault(first.Telemetry(t))

	if _, err := embedder.Embed(t.Context(), "first"); err != nil {
		t.Fatal(err)
	}

	second := telemetrytest.New()
	telemetry.SetDefault(second.Telemetry(t))

	if _, err := embedder.Embed(t.Context(), "second"); err != nil {
		t.Fatal(err)
	}

	first.AssertSpan(t, "embeddings embed-1")
	second.AssertSpan(t, "embeddings embed-1")
}

// TestModelLayersPublishMergedSnapshot checks layer merging, role settings and
// independent Config reporting records.
func TestModelLayersPublishMergedSnapshot(t *testing.T) {
	t.Parallel()

	driver := newStub()
	bus := event.New()
	service := telemetry.New(nil)
	options := llm.Options{
		Telemetry: service,
		Events:    bus,
		Provider:  "first",
		MaxTokens: 12,
		MaxSteps:  2,
	}
	model := llm.New(driver, "gpt-5.2", options, {
		MaxTokens: 24,
		Provider:  "final",
	})

	options.MaxTokens = 99
	options.Events = nil

	config := model.Config()

	if config != (llm.Config{
		Telemetry: service,
		Events:    bus,
		Provider:  "final",
		MaxTokens: 24,
		MaxSteps:  2,
	}) {
		t.Fatalf("completed settings changed: %+v", config)
	}

	config.MaxTokens = 77
	config.Provider = "mutated"

	if model.Config().MaxTokens != 24 || model.Config().Provider != "final" {
		t.Fatal("Config exposed mutable root")
	}

	if model.Driver() != driver {
		t.Fatal("model changed driver")
	}
}

// TestEmbedderLayersPublishMergedSnapshot checks that embedder layers merge
// without exposing generation-only settings or retained root state.
func TestEmbedderLayersPublishMergedSnapshot(t *testing.T) {
	t.Parallel()

	bus := event.New()
	service := telemetry.New(nil)
	options := llm.EmbedderOptions{
		Telemetry:  service,
		Events:     bus,
		Provider:   "first",
		Dimensions: 2,
		Purpose:    llm.PurposeDocument,
	}
	embedder := llm.NewEmbedder(newStub(), "embed-1", options, {
		Dimensions: 3,
		Purpose:    llm.PurposeQuery,
		Provider:   "final",
	})

	options.Dimensions = 99
	options.Events = nil

	config := embedder.Config()

	if config != (llm.Config{
		Telemetry:  service,
		Events:     bus,
		Provider:   "final",
		Dimensions: 3,
		Purpose:    llm.PurposeQuery,
	}) {
		t.Fatalf("completed settings changed: %+v", config)
	}

	config.Dimensions = 77
	config.Provider = "mutated"

	if embedder.Config().Dimensions != 3 || embedder.Config().Provider != "final" {
		t.Fatal("Config exposed mutable root")
	}
}

// TestLLMOptionsHaveOnlyApplicableFields prevents an ignored-role setting from
// reappearing on either options type.
func TestLLMOptionsHaveOnlyApplicableFields(t *testing.T) {
	t.Parallel()

	for kind, want := range map[reflect.Type][]string{
		reflect.TypeFor[llm.Options]():         []string{"Telemetry", "Events", "Provider", "MaxTokens", "MaxSteps"},
		reflect.TypeFor[llm.EmbedderOptions](): []string{"Telemetry", "Events", "Provider", "Dimensions", "Purpose"},
	} {
		var got []string

		for field := range kind.Fields() {
			got = append(got, field.Name)
		}

		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s fields = %v, want %v", kind, got, want)
		}
	}
}

// TestLLMConstructionWithoutOptionsKeepsDefaults checks that omitted options
// leave the defaults, including the embedder's unspecified purpose, and keep
// the lazy required-input validation: no constructor invokes the absent driver.
func TestLLMConstructionWithoutOptionsKeepsDefaults(t *testing.T) {
	t.Parallel()

	if llm.New(nil, "").Config() != (llm.Config{}) {
		t.Fatal("model defaults changed")
	}

	if llm.NewEmbedder(nil, "").Config() != (llm.Config{Purpose: llm.PurposeUnspecified}) {
		t.Fatal("embedder defaults changed")
	}
}
