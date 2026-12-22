package openfeaturefeature_test

import (
	"context"
	"testing"

	"github.com/open-feature/go-sdk/openfeature"

	"arkoren.dev/core/service/feature"
	"arkoren.dev/driver/openfeature/openfeaturefeature"
)

// TestOptionsDetachAmbientContext verifies construction copies the outer
// attribute map, so edits to the caller's map afterwards cannot reach the
// provider, and that a later layer replaces the earlier context whole.
func TestOptionsDetachAmbientContext(t *testing.T) {
	t.Parallel()

	attributes := map[string]any{
		"env": "prod",
	}
	provider := &stub{}
	driver := openfeaturefeature.New(provider, {
		EvaluationContext: openfeature.NewTargetlessEvaluationContext(map[string]any{
			"env": "earlier",
		}),
	}, {
		EvaluationContext: openfeature.NewEvaluationContext("service", attributes),
	})

	attributes["env"] = "later"

	if err := driver.Start(t.Context()); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := driver.Stop(context.Background()); err != nil {
			t.Error(err)
		}
	})

	_, err := driver.Evaluate(t.Context(), feature.Request{
		Key:  "flag",
		Kind: feature.KindBool,
	})

	if err != nil {
		t.Fatal(err)
	}

	if got := *provider.last.Load(); got["env"] != "prod" {
		t.Fatalf("ambient context = %v", got)
	}
}

// TestOmittedOptionsConstructDriver checks that no layers and an empty layer
// construct a driver without ambient context or provider initialization.
func TestOmittedOptionsConstructDriver(t *testing.T) {
	t.Parallel()

	if openfeaturefeature.New(&stub{}) == nil {
		t.Fatal("no layers failed")
	}

	if openfeaturefeature.New(&stub{}, {}) == nil {
		t.Fatal("empty layer failed")
	}
}
