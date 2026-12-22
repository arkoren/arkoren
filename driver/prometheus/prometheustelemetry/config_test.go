package prometheustelemetry

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// TestOptionsLaterLiteralWins verifies each non-zero field of a later literal
// replaces the earlier value without cloning the caller's registry.
func TestOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	registry := prometheus.NewRegistry()
	driver := New({
		Registerer: registry,
		Namespace:  "first",
	}, {
		Namespace: "final",
	})

	if driver.config.Namespace != "final" {
		t.Fatalf("namespace = %q", driver.config.Namespace)
	}

	if driver.config.Registerer != registry || driver.config.Gatherer != registry {
		t.Fatal("native registry was cloned or replaced")
	}
}

// TestOptionsExplicitOffSurvivesLimitNormalization distinguishes the initial
// recommendations from the final zero-limit normalization.
func TestOptionsExplicitOffSurvivesLimitNormalization(t *testing.T) {
	t.Parallel()

	driver := New({
		DisableRuntimeMetrics: true,
		DisableTargetInfo:     true,
		MaxSeries:             0,
		MaxInstruments:        0,
	})

	if !driver.config.DisableRuntimeMetrics || !driver.config.DisableTargetInfo {
		t.Fatal("explicit disable was overwritten")
	}

	if driver.config.MaxSeries != 1000 || driver.config.MaxInstruments != 1000 {
		t.Fatal("zero limits did not normalize to finite defaults")
	}
}

// TestOptionsEmptyExpansionsPublishFreshDefaults checks zero literals keep the
// recommended built-ins on and each construction owns an isolated default
// registry.
func TestOptionsEmptyExpansionsPublishFreshDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options
	first := New(layers...)
	second := New(Options{})

	if first.config.DisableRuntimeMetrics || second.config.DisableTargetInfo {
		t.Fatal("recommended defaults are disabled")
	}

	if first.config.Registerer == second.config.Registerer {
		t.Fatal("default registry was shared")
	}
}

// TestOptionsTypedNilRegistryIsPreserved keeps the native interface contract: a
// typed-nil registry is stored as given, not treated as an omitted registerer,
// so Start and Handler can reject it.
func TestOptionsTypedNilRegistryIsPreserved(t *testing.T) {
	t.Parallel()

	var missing *prometheus.Registry

	driver := New({
		Registerer: missing,
		Gatherer:   missing,
	})

	registry, ok := driver.config.Registerer.(*prometheus.Registry)

	if !ok || registry != nil {
		t.Fatal("typed-nil registry was normalized or replaced")
	}

	gatherer, ok := driver.config.Gatherer.(*prometheus.Registry)

	if !ok || gatherer != nil {
		t.Fatal("typed-nil gatherer was normalized or replaced")
	}
}
