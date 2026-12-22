package oteltelemetry

import (
	"testing"

	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// TestOptionsLaterLiteralWins verifies each non-zero field of a later literal
// replaces the earlier value while untouched fields survive.
func TestOptionsLaterLiteralWins(t *testing.T) {
	t.Parallel()

	driver := New({
		Endpoint: "first",
		Protocol: ProtocolGRPC,
	}, {
		Endpoint: "final",
	})

	if driver.config.Endpoint != "final" || driver.config.Protocol != ProtocolGRPC {
		t.Fatalf("endpoint = %q, protocol = %q", driver.config.Endpoint, driver.config.Protocol)
	}
}

// TestOptionsCopyHeaders checks the merged driver does not alias the caller's
// header map, so a later edit to it cannot change exporter credentials.
func TestOptionsCopyHeaders(t *testing.T) {
	t.Parallel()

	headers := map[string]string{
		"X-Tenant": "original",
	}
	driver := New({
		Headers: headers,
	})

	headers["X-Tenant"] = "mutated"

	if driver.config.Headers["X-Tenant"] != "original" {
		t.Fatal("driver aliases the caller's header map")
	}
}

// TestOptionsDefaultsAndDisable separates the recommended defaults from the
// explicit switches: the zero Options keeps runtime metrics and the global error
// handler on in the pipeline configuration, and each Disable field turns exactly
// its own behavior off.
func TestOptionsDefaultsAndDisable(t *testing.T) {
	t.Parallel()

	defaults := New().config.native()

	if !defaults.RuntimeMetrics || !defaults.GlobalErrorHandler {
		t.Fatal("recommended defaults are not enabled")
	}

	runtime := New({
		DisableRuntimeMetrics: true,
	}).config.native()

	if runtime.RuntimeMetrics || !runtime.GlobalErrorHandler {
		t.Fatalf("DisableRuntimeMetrics: runtime = %v, handler = %v", runtime.RuntimeMetrics, runtime.GlobalErrorHandler)
	}

	handler := New({
		DisableGlobalErrorHandler: true,
	}).config.native()

	if !handler.RuntimeMetrics || handler.GlobalErrorHandler {
		t.Fatalf("DisableGlobalErrorHandler: runtime = %v, handler = %v", handler.RuntimeMetrics, handler.GlobalErrorHandler)
	}
}

// TestOptionsDisableIsSticky documents that a later literal cannot switch a
// disabled behavior back on, because false is the zero value and never replaces.
func TestOptionsDisableIsSticky(t *testing.T) {
	t.Parallel()

	driver := New({
		DisableRuntimeMetrics: true,
	}, {
		Endpoint: "collector:4318",
	})

	if !driver.config.DisableRuntimeMetrics {
		t.Fatal("a later literal re-enabled runtime metrics")
	}
}

// TestOptionsEmptyExpansionsUseFreshDefaults verifies zero literals publish
// independent defaults.
func TestOptionsEmptyExpansionsUseFreshDefaults(t *testing.T) {
	t.Parallel()

	var layers []Options

	first := New(layers...)
	second := New(Options{})
	first.config.Endpoint = "changed"

	if second.config.Endpoint != "" || second.config.DisableRuntimeMetrics {
		t.Fatal("zero-literal constructors did not publish fresh defaults")
	}
}

// TestOptionsNativeHandlesRemainShared verifies native providers and hooks are
// retained, not invoked or recursively cloned during construction.
func TestOptionsNativeHandlesRemainShared(t *testing.T) {
	t.Parallel()

	traces := sdktrace.NewTracerProvider()
	metrics := sdkmetric.NewMeterProvider()
	logs := sdklog.NewLoggerProvider()
	propagator := &propagation.TraceContext{}
	sampler := sdktrace.AlwaysSample()
	driver := New({
		TracerProvider: traces,
		MeterProvider:  metrics,
		LoggerProvider: logs,
		Propagator:     propagator,
		Sampler:        sampler,
	})

	if driver.config.TracerProvider != traces || driver.config.MeterProvider != metrics {
		t.Fatal("native trace or meter provider was replaced")
	}

	if driver.config.LoggerProvider != logs || driver.config.Propagator != propagator {
		t.Fatal("native logger provider or propagator was replaced")
	}

	if driver.config.Sampler != sampler {
		t.Fatal("sampler was replaced")
	}
}
