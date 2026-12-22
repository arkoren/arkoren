package workflow_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"arkoren.dev/core/service/workflow"
)

// TestRegistryNormalizesInfiniteBackoffFactor keeps accepted step policies
// finite and deterministic rather than overflowing or multiplying zero by Inf.
func TestRegistryNormalizesInfiniteBackoffFactor(t *testing.T) {
	t.Parallel()

	step := workflow.NewStep("retry", func(_ context.Context, input string) (string, error) {
		return input, nil
	}, {
		Backoff: {
			Initial: time.Second,
			Factor:  math.Inf(1),
			Max:     -1,
		},
	})

	registry, err := workflow.Handlers(step)

	if err != nil {
		t.Fatal(err)
	}

	handler, ok := registry.Step("retry")

	if !ok {
		t.Fatal("step was not registered")
	}

	if got := handler.Spec.Backoff(2); got != time.Second {
		t.Fatalf("nonfinite factor did not select constant backoff: %s", got)
	}
}

// TestStepDeriveLayersOverStoredPolicy verifies Derive replaces only the fields
// the literal sets, keeps the stored backoff and timeout without reapplying
// defaults, and leaves the base policy unchanged.
func TestStepDeriveLayersOverStoredPolicy(t *testing.T) {
	t.Parallel()

	base := workflow.NewStep("draft", noopStep, {
		Attempts: 4,
		Backoff: {
			Initial: 2 * time.Second,
			Factor:  3,
			Max:     time.Minute,
		},
		Timeout: -1,
	})

	derived := base.Derive({
		Attempts: 2,
	}, {
		Backoff: {
			Max: -1,
		},
	})

	registry, err := workflow.Handlers(derived)

	if err != nil {
		t.Fatal(err)
	}

	handler, _ := registry.Step("draft")
	want := workflow.StepSpec{
		Attempts: 2,
		Initial:  2 * time.Second,
		Factor:   3,
	}

	if handler.Spec != want {
		t.Fatalf("derived options = %+v", handler.Spec)
	}

	baseRegistry, err := workflow.Handlers(base.Derive())

	if err != nil {
		t.Fatal(err)
	}

	baseHandler, _ := baseRegistry.Step("draft")

	if baseHandler.Spec.Attempts != 4 || baseHandler.Spec.Timeout != 0 || baseHandler.Spec.Max != time.Minute {
		t.Fatalf("base changed: %+v", baseHandler.Spec)
	}
}

// TestStepBackoffNormalizesNaNAndKeepsZeroCap preserves normalization at the
// builder boundary, including the explicit unlimited-cap and zero-delay values.
func TestStepBackoffNormalizesNaNAndKeepsZeroCap(t *testing.T) {
	t.Parallel()

	step := workflow.NewStep("backoff", noopStep, {
		Backoff: {
			Initial: -1,
			Factor:  math.NaN(),
			Max:     -1,
		},
	})

	registry, err := workflow.Handlers(step)

	if err != nil {
		t.Fatal(err)
	}

	handler, _ := registry.Step("backoff")
	want := workflow.StepSpec{
		Attempts: 1,
		Factor:   1,
		Timeout:  time.Minute,
	}

	if handler.Spec != want {
		t.Fatalf("backoff options = %+v", handler.Spec)
	}
}

// TestStepBackoffRejectsNegativeCap reports invalid backoff construction before
// any runtime work, rather than treating a negative cap as unlimited.
func TestStepBackoffRejectsNegativeCap(t *testing.T) {
	t.Parallel()

	step := workflow.NewStep("backoff", noopStep, {
		Backoff: {
			Initial: time.Second,
			Factor:  2,
			Max:     -time.Second,
		},
	})

	if _, err := workflow.Handlers(step); !errors.Is(err, workflow.ErrInvalidOptions) {
		t.Fatalf("negative cap = %v", err)
	}
}

// TestRegisteredDerivedStepSnapshotsFunction proves deriving preserves the
// typed body and registration detaches it from later pointer assignment.
func TestRegisteredDerivedStepSnapshotsFunction(t *testing.T) {
	t.Parallel()

	base := workflow.NewStep("snapshot", func(_ context.Context, input string) (string, error) {
		return "original:" + input, nil
	})

	derived := base.Derive({
		Attempts: 3,
	})
	*base = *workflow.NewStep("base-replacement", noopStep)

	registry, err := workflow.Handlers(derived)

	if err != nil {
		t.Fatal(err)
	}

	*derived = *workflow.NewStep("derived-replacement", noopStep)
	handler, _ := registry.Step("snapshot")

	input, err := workflow.EncodeValue(nil, "input")

	if err != nil {
		t.Fatal(err)
	}

	output, err := handler.Handle(t.Context(), input)

	if err != nil {
		t.Fatal(err)
	}

	var result string

	if err := workflow.DecodeValue(nil, output, &result); err != nil {
		t.Fatal(err)
	}

	if result != "original:input" || handler.Spec.Attempts != 3 {
		t.Fatalf("registered step changed: %q, %+v", result, handler.Spec)
	}
}

// TestDeriveReturnsCopy checks that local step policy edits publish a distinct
// handle while preserving the base registration and shared step identity.
func TestDeriveReturnsCopy(t *testing.T) {
	base := workflow.NewStep("copy", noopStep)
	derived := base.Derive({
		Attempts: 3,
	})

	if base == derived {
		t.Fatal("setter must return a copy")
	}

	registry, err := workflow.Handlers(base)

	if err != nil {
		t.Fatalf("Handlers: %v", err)
	}

	if handler, _ := registry.Step("copy"); handler.Spec.Attempts != 1 {
		t.Fatalf("base attempts = %d; the setter mutated the receiver", handler.Spec.Attempts)
	}

	if derived.Name() != "copy" {
		t.Fatalf("derived name = %q", derived.Name())
	}
}

// TestStepOptions checks publication and retry-delay calculation for a custom
// step policy, including normalization of zero attempts to one execution.
func TestStepOptions(t *testing.T) {
	step := workflow.NewStep("opts", noopStep, {
		Attempts: 4,
		Backoff: {
			Initial: time.Second,
			Factor:  3,
			Max:     10 * time.Second,
		},
		Timeout: 5 * time.Second,
	})

	registry, _ := workflow.Handlers(step)
	options := registry.Steps()[0].Spec

	if options.Attempts != 4 || options.Initial != time.Second || options.Factor != 3 ||
		options.Max != 10*time.Second || options.Timeout != 5*time.Second {
		t.Fatalf("options = %+v", options)
	}

	want := []time.Duration{time.Second, 3 * time.Second, 9 * time.Second, 10 * time.Second}

	for n, delay := range want {
		if got := options.Backoff(n + 1); got != delay {
			t.Errorf("Backoff(%d) = %v; want %v", n+1, got, delay)
		}
	}

	retry := workflow.NewStep("zero", noopStep, {
		Attempts: 0,
	})

	registry, _ = workflow.Handlers(retry)

	if got := registry.Steps()[0].Spec.Attempts; got != 1 {
		t.Fatalf("Retry(0) attempts = %d; want 1", got)
	}
}
