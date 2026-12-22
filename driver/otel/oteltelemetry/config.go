package oteltelemetry

import (
	"arkoren.dev/driver/otel/oteltelemetry/internal/sdk"

	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// Protocol is the OTLP transport used by driver-owned exporters. Empty resolves
// the signal-specific environment variable, then the generic variable, then
// ProtocolHTTP. Unsupported values fail at Start for a driver-owned signal.
//
//	driver := oteltelemetry.New({
//		Protocol: oteltelemetry.ProtocolHTTP,
//	})
//	_ = driver
type Protocol string

const (
	// ProtocolGRPC exports over OTLP/gRPC, which defaults to port 4317.
	//
	//	driver := oteltelemetry.New({
	//		Protocol: oteltelemetry.ProtocolGRPC,
	//	})
	//	_ = driver
	ProtocolGRPC Protocol = "grpc"

	// ProtocolHTTP exports over OTLP/HTTP with protobuf bodies, which defaults
	// to port 4318. It is the default protocol, as in the OpenTelemetry
	// specification.
	//
	//	driver := oteltelemetry.New({
	//		Protocol: oteltelemetry.ProtocolHTTP,
	//	})
	//	_ = driver
	ProtocolHTTP Protocol = "http/protobuf"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field: empty connection settings retain the
// native OpenTelemetry environment chain, and runtime metrics and the global
// error handler are on. When [New] receives several literals, each non-zero
// field of a later one replaces the earlier value (see [options.Merge]). The
// record holds exporter headers, which often carry an API key: its String,
// GoString and LogValue methods print every header value as "[REDACTED]",
// while the field keeps the raw values. Native providers and hooks stay shared
// handles, never cloned or invoked by construction.
//
// Example:
//
//	driver := oteltelemetry.New({
//		Endpoint:              "collector:4318",
//		DisableRuntimeMetrics: true,
//	})
//	service := telemetry.New(driver)
//	_ = service
type Options struct {
	// Endpoint is the collector address of every signal, either host:port or
	// a full URL such as https://collector:4318 (http disables TLS, and HTTP
	// exports append /v1/traces, /v1/metrics, /v1/logs). Empty uses
	// OTEL_EXPORTER_OTLP_ENDPOINT. Explicit URLs must use HTTP(S) without
	// credentials, nonempty query, or fragment; use Headers for exporter
	// authentication. URL errors do not echo the supplied address. Validation
	// and exporter creation are deferred until Start.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Endpoint: "collector:4318",
	//	}
	//	_ = options
	Endpoint string

	// Protocol is the OTLP transport. Empty uses OTEL_EXPORTER_OTLP_PROTOCOL
	// and then [ProtocolHTTP]. Unsupported values fail at Start, not during
	// construction.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Protocol: oteltelemetry.ProtocolGRPC,
	//	}
	//	_ = options
	Protocol Protocol

	// Insecure disables TLS towards the collector. False, the default, defers
	// to OTEL_EXPORTER_OTLP_INSECURE and the endpoint scheme; it does not force
	// TLS over an HTTP endpoint.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Insecure: true,
	//	}
	//	_ = options
	Insecure bool

	// Headers are extra request headers or gRPC metadata sent with every
	// export, such as an API key. Empty uses OTEL_EXPORTER_OTLP_HEADERS. The
	// map is copied when literals are merged.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Headers: map[string]string{
	//			"X-Tenant": "operations",
	//		},
	//	}
	//	_ = options
	Headers map[string]string

	// Sampler decides which traces are recorded. Nil uses the SDK default,
	// which reads OTEL_TRACES_SAMPLER and OTEL_TRACES_SAMPLER_ARG. It is
	// retained without being invoked; an externally supplied tracer provider
	// ignores it.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Sampler: sdktrace.AlwaysSample(),
	//	}
	//	_ = options
	Sampler sdktrace.Sampler

	// TracerProvider replaces the provider the driver would build. The caller
	// owns it: the driver flushes it on shutdown but never shuts it down, and
	// ignores Endpoint, Protocol, Insecure, Headers, and Sampler for traces.
	// Nil, the default, creates a driver-owned provider at Start.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		TracerProvider: sdktrace.NewTracerProvider(),
	//	}
	//	_ = options
	TracerProvider trace.TracerProvider

	// MeterProvider replaces the provider the driver would build. The caller
	// owns it, as with TracerProvider; Stop flushes but never shuts it down.
	// Driver-installed runtime callbacks are unregistered on Stop or failed
	// Start. Nil, the default, creates a driver-owned provider at Start;
	// typed-nil pointers are invalid.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		MeterProvider: sdkmetric.NewMeterProvider(),
	//	}
	//	_ = options
	MeterProvider metric.MeterProvider

	// LoggerProvider replaces the provider the driver would build. The caller
	// owns it, as with TracerProvider. Nil, the default, creates a driver-owned
	// provider at Start.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		LoggerProvider: sdklog.NewLoggerProvider(),
	//	}
	//	_ = options
	LoggerProvider log.LoggerProvider

	// Propagator reads and writes trace context. Nil uses W3C Trace Context
	// together with W3C Baggage. It is retained without being invoked.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		Propagator: propagation.TraceContext{},
	//	}
	//	_ = options
	Propagator propagation.TextMapPropagator

	// DisableRuntimeMetrics turns off the Go runtime metrics (memory, GC,
	// goroutines) the driver reports through the meter provider by default.
	// Callback registrations belong to the driver even when MeterProvider is
	// borrowed; Stop releases them without shutting down that provider.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		DisableRuntimeMetrics: true,
	//	}
	//	_ = options
	DisableRuntimeMetrics bool

	// DisableGlobalErrorHandler stops the driver from routing OpenTelemetry SDK
	// errors, which the SDK reports through a process-wide handler, to the
	// application's logger. By default Start calls
	// [go.opentelemetry.io/otel.SetErrorHandler], the only way to observe
	// errors of asynchronous exporters. The installed handler is not restored
	// on Stop or startup failure; applications with a process-wide SDK logging
	// policy should disable it and own that policy.
	//
	// Example:
	//
	//	options := oteltelemetry.Options{
	//		DisableGlobalErrorHandler: true,
	//	}
	//	_ = options
	DisableGlobalErrorHandler bool
}

// native converts completed driver settings for the private pipeline. Protocol
// retains its public defined identity in this package; only its wire value
// crosses the boundary. The disable switches are inverted into the pipeline's
// enabled flags, so the zero Options keeps both recommended behaviors on.
// Headers are already detached by the merge, while native handles intentionally
// remain shared.
func (settings Options) native() sdk.Config {
	return sdk.Config{
		Endpoint:           settings.Endpoint,
		Protocol:           string(settings.Protocol),
		Insecure:           settings.Insecure,
		Headers:            settings.Headers,
		Sampler:            settings.Sampler,
		TracerProvider:     settings.TracerProvider,
		MeterProvider:      settings.MeterProvider,
		LoggerProvider:     settings.LoggerProvider,
		Propagator:         settings.Propagator,
		RuntimeMetrics:     !settings.DisableRuntimeMetrics,
		GlobalErrorHandler: !settings.DisableGlobalErrorHandler,
	}
}
