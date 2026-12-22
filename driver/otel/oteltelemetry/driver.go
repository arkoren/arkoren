package oteltelemetry

import (
	"sync"
	"sync/atomic"

	"arkoren.dev/core/options"
	"arkoren.dev/driver/otel/oteltelemetry/internal/sdk"
)

// Driver is the OpenTelemetry implementation of the telemetry TraceDriver,
// MetricDriver, and LogDriver. Create it with [New]; it does nothing until the
// application starts it.
//
// Without options, Start uses the standard variables:
//
//   - OTEL_SDK_DISABLED=true turns every signal into a no-op.
//   - OTEL_EXPORTER_OTLP_PROTOCOL (and the _TRACES_, _METRICS_, _LOGS_
//     variants) selects "grpc" or "http/protobuf", the default.
//   - OTEL_EXPORTER_OTLP_ENDPOINT, _HEADERS, _INSECURE, _TIMEOUT, _CERTIFICATE
//     and their per-signal variants are read by the OTLP exporters.
//   - OTEL_TRACES_EXPORTER, OTEL_METRICS_EXPORTER, and OTEL_LOGS_EXPORTER
//     accept "otlp" (default) or "none". Other values, such as "console",
//     fail Start.
//   - OTEL_SERVICE_NAME and OTEL_RESOURCE_ATTRIBUTES describe the process.
//     Values in the telemetry Setup, when non-empty, win over them.
//   - OTEL_TRACES_SAMPLER and OTEL_TRACES_SAMPLER_ARG choose the sampler.
//
// The driver shuts down only what it created. Providers passed through
// [Options.TracerProvider], [Options.MeterProvider], and [Options.LoggerProvider] belong to
// the caller: Stop flushes them when they support it and leaves them
// running. The driver never calls [go.opentelemetry.io/otel.SetTracerProvider]
// or the other global setters. The one global it touches is the SDK error handler, see
// [Options.DisableGlobalErrorHandler].
//
// A Driver is safe for concurrent use.
//
//	driver := oteltelemetry.New({
//		DisableGlobalErrorHandler: true,
//	})
//	service := telemetry.New(driver)
//	_ = service
type Driver struct {
	// config is the configuration given to New.
	config Options

	// mutex serializes Start and Stop.
	mutex sync.Mutex

	// phase is the lifecycle phase, guarded by mutex.
	phase phase

	// state holds the running signals, or nil while the driver is inactive.
	state atomic.Pointer[sdk.State]
}

// New returns a Driver that applies the trailing [Options] literals. It only
// stores the merged configuration; no exporter is created and nothing is
// validated until Start. Each non-zero field of a later literal replaces the
// earlier value, and a zero [Options] enables runtime metrics and the global
// error handler. Headers are copied; native providers remain shared.
//
//	driver := oteltelemetry.New({
//		Endpoint: "collector:4317",
//		Protocol: oteltelemetry.ProtocolGRPC,
//		Insecure: true,
//	})
//	service := telemetry.New(driver)
//	_ = service
func New(layers ...Options) *Driver {
	return &Driver{
		config: options.Merge(layers),
	}
}
