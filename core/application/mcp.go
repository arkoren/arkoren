package application

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"runtime"

	appdiagnostic "arkoren.dev/core/application/internal/diagnostic"
	"arkoren.dev/core/internal/diagnostic"
	"arkoren.dev/core/mcp"
	"arkoren.dev/core/options"
	"arkoren.dev/core/service/telemetry/memorytelemetry"
)

// MCPToolsOptions configures [Composer.MCPTools]. It sizes only the diagnostic
// capture that the call attaches; transport, authentication, authorization and
// other owners' tools belong in composition. Every field is optional: zero
// selects the default capacity and a negative value disables that kind of
// capture. Existing configured memory telemetry keeps its own capacities.
// When several literals are given, each non-zero field of a later one replaces
// the earlier value (see [options.Merge]).
//
// Example:
//
//	tools := composer.Must(composer.MCPTools("app", {
//		Spans:  100,
//		Events: -1,
//	}))
type MCPToolsOptions struct {
	// Spans bounds finished spans. Zero selects 2000; negative keeps none.
	Spans int

	// Logs bounds log records. Zero selects 5000; negative keeps none.
	Logs int

	// Series bounds label combinations per instrument. Zero selects 1000;
	// negative keeps no metrics.
	Series int

	// Events bounds event metadata records, never payloads. Zero selects 500;
	// negative keeps none and omits the events tool.
	Events int
}

// Default capture capacities used when an [MCPToolsOptions] field is zero.
const (
	defaultCaptureSpans  = 2000
	defaultCaptureLogs   = 5000
	defaultCaptureSeries = 1000
	defaultCaptureEvents = 500
)

// MCPTools creates SDK-independent application and telemetry tools during synchronous
// composition. Prefix must be nonempty and is used directly: "app" produces
// app.info, app.health, app.started, app.healthy, app.ready, app.events,
// app.traces, app.trace, app.logs, and app.metrics. CLI groups use the same prefix.
// A negative Events limit omits the events tool. Other tools remain available
// even when their record/series retention is disabled. Existing memory stores
// keep their limits.
// An empty prefix returns mcp.ErrInvalidTool before capture. Calling outside
// composition returns ErrInvalidPhase. The layers are merged as [MCPToolsOptions]
// describes.
//
// Capture reuses configured memory telemetry or attaches an observer preserving
// the primary backend's trace IDs. An unconfigured app gains trace IDs and log
// capture before its first startup hook. Events retain names, payload types,
// and trace IDs only. Each call attaches its own capture; call once per app.
// Declaration errors are returned after capture attachment without rollback.
// No transport, authentication, or HTTP dispatch is performed here.
//
// Example:
//
//	tools := composer.Must(composer.MCPTools("app"))
func (composer *Composer) MCPTools(prefix string, layers ...MCPToolsOptions) ([]mcp.Tool, error) {
	application := composer.application
	allowed := composer.scope.Wiring()

	if !allowed {
		return nil, fmt.Errorf("mcp tools: must be called during composition: %w", ErrInvalidPhase)
	}

	if prefix == "" {
		return nil, fmt.Errorf("mcp tools: prefix must be nonempty: %w", mcp.ErrInvalidTool)
	}

	limits := options.Merge(layers)
	limits.Spans = cmp.Or(limits.Spans, defaultCaptureSpans)
	limits.Logs = cmp.Or(limits.Logs, defaultCaptureLogs)
	limits.Series = cmp.Or(limits.Series, defaultCaptureSeries)
	limits.Events = cmp.Or(limits.Events, defaultCaptureEvents)
	application.telemetryConfigured = true

	store, err := application.diagnosticStore(limits)

	if err != nil {
		return nil, err
	}

	events, err := application.captureEvents(limits.Events)

	if err != nil {
		return nil, err
	}

	tools := append(application.diagnosticTools(prefix, events), store.MCPTools(prefix)...)

	for _, tool := range tools {
		if err := tool.Err(); err != nil {
			return nil, err
		}
	}

	return tools, nil
}

// diagnosticStore reuses configured memory capture or starts an observer before
// app startup. The observer owns no I/O and follows application telemetry.
func (application *Application) diagnosticStore(limits MCPToolsOptions) (*memorytelemetry.Driver, error) {
	if store, ok := application.telemetry.DriverAs[*memorytelemetry.Driver](); ok {
		return store, nil
	}

	store := memorytelemetry.New({
		MaxSpans:  limits.Spans,
		MaxLogs:   limits.Logs,
		MaxSeries: limits.Series,
	})

	if err := store.Start(context.Background(), application.setup); err != nil {
		return nil, fmt.Errorf("mcp tools: start telemetry store: %w", err)
	}

	application.telemetry.Observe(store)

	return store, nil
}

// captureEvents subscribes for the application's lifetime. No payload value is
// retained, so a diagnostic event cannot disclose application data.
func (application *Application) captureEvents(limit int) (*appdiagnostic.Ring, error) {
	if limit <= 0 {
		return nil, nil
	}

	events := appdiagnostic.NewRing(limit)

	if _, err := application.events.ListenRegex(regexp.MustCompile(""), events.Record); err != nil {
		return nil, fmt.Errorf("mcp tools: subscribe to events: %w", err)
	}

	return events, nil
}

// infoView pairs application identity/build information with runtime statistics.
type infoView struct {
	// Info is the application identity and lifecycle snapshot, embedded on the wire.
	Info

	// Runtime contains a fresh process runtime snapshot.
	Runtime runtimeView `json:"runtime"`
}

// runtimeView holds the process runtime snapshot. Byte counts are plain
// numbers; the CLI shows them in readable units.
type runtimeView struct {
	// Goroutines counts current goroutines.
	Goroutines int `json:"goroutines"`
	// HeapAllocBytes is allocated heap bytes.
	HeapAllocBytes uint64 `json:"heap_alloc_bytes"`
	// SysBytes is memory obtained from the operating system.
	SysBytes uint64 `json:"sys_bytes"`
	// NumGC counts completed garbage collections.
	NumGC uint32 `json:"num_gc"`
	// GOMAXPROCS is the parallel thread limit.
	GOMAXPROCS int `json:"gomaxprocs"`
}

// diagnosticInfo takes a fresh runtime observation alongside retained build
// and lifecycle information. Runtime sampling does not mutate app state.
func (application *Application) diagnosticInfo(context.Context, mcp.NoInput) (infoView, error) {
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)

	return infoView{Info: application.Info(), Runtime: runtimeView{
		Goroutines: runtime.NumGoroutine(), HeapAllocBytes: memory.HeapAlloc,
		SysBytes: memory.Sys, NumGC: memory.NumGC, GOMAXPROCS: runtime.GOMAXPROCS(0),
	}}, nil
}

// diagnosticTools binds explicit application observations to private declarations.
func (application *Application) diagnosticTools(group string, events *appdiagnostic.Ring) []mcp.Tool {
	info := mcp.NewTool(group+".info", application.diagnosticInfo, diagnostic.ReadOnly, {
		Description: "Application identity, build, lifecycle state, and Go runtime",
		CLI: {
			Group:     group,
			Operation: "info",
			Summary:   "The application: identity, health, events, traces, logs, and metrics",
			Role:      "identity",
		},
	})

	owner := &appdiagnostic.Owner{
		State: func() string { return application.State().String() },
		Started: func() appdiagnostic.StartedView {
			state, startedAt := application.execution.Snapshot()

			return appdiagnostic.StartedView{Started: !startedAt.IsZero(), State: state, StartedAt: startedAt}
		},
		Ready: func() appdiagnostic.ReadyView {
			report := application.readyReport()
			view := appdiagnostic.ReadyView{Ready: report.Status == statusOK, Reason: report.Reason}

			if !view.Ready && view.Reason == "" {
				view.Reason = "health checks failed"
			}

			return view
		},
		Health: application.health, Details: application.healthDetails,
	}

	return owner.Tools(group, info, events)
}
