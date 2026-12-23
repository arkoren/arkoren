package memorytelemetry

import (
	"context"
	"encoding/json/jsontext"
	"regexp"

	"arkoren.dev/core/internal/diagnostic"
	"arkoren.dev/core/mcp"
	"arkoren.dev/foundation/validate"
)

const (
	// defaultTraceLimit is the number of summaries returned when "limit" is
	// absent.
	defaultTraceLimit = 20

	// defaultLogLimit is the number of log records returned when "limit" is
	// absent.
	defaultLogLimit = 100
)

// ErrTraceNotFound is the safe MCP failure the trace operation returns when no
// recorded trace has the requested ID or ID prefix. The trace may have been
// evicted from the ring.
//
// Example:
//
//	failure, ok := mcp.ToolFailureInfo(memorytelemetry.ErrTraceNotFound)
//	if ok { fmt.Println(failure.Code) }
var ErrTraceNotFound = mcp.ToolFailure("trace_not_found", "No recorded trace has that ID; it may have been evicted", nil)

// ErrAmbiguousTrace is the safe MCP failure the trace operation returns when a
// trace ID prefix matches more than one recorded trace. It lists no
// candidates; retry with a longer prefix.
//
// Example:
//
//	failure, ok := mcp.ToolFailureInfo(memorytelemetry.ErrAmbiguousTrace)
//	if ok { fmt.Println(failure.Code) }
var ErrAmbiguousTrace = mcp.ToolFailure("ambiguous_trace", "The prefix matches more than one trace; use a longer prefix", nil)

// hexPattern matches the characters of a trace ID or a prefix of one.
var hexPattern = regexp.MustCompile(`^[0-9a-fA-F]+$`)

// MCPTools publishes SDK-independent read-only diagnostics over retained
// traces, trace trees, logs, and metrics. Empty prefix produces unqualified
// names in the telemetry CLI group; a nonempty prefix produces prefix.traces,
// prefix.trace, prefix.logs, and prefix.metrics in that prefix's CLI group.
// Native roles identify each diagnostic operation independently of its name.
// Applications compose these declarations explicitly with other owners' tools.
//
// The declarations own no resources and do not start the driver. Retention
// follows [Options.MaxSpans], [Options.MaxLogs], and [Options.MaxSeries]. Logs
// support history snapshots, immediate tail anchoring, and bounded continuation
// polling. Reset invalidates the store generation and returns a fresh tail
// with instance_changed. Malformed/foreign/future cursors return safe failures.
// Availability and outer transport authentication remain composition concerns.
//
// Example:
//
//	store := memorytelemetry.New()
//	tools := store.MCPTools("memory")
//	for _, tool := range tools {
//		if err := tool.Err(); err != nil { return err }
//	}
func (driver *Driver) MCPTools(prefix string) []mcp.Tool {
	group, stem := "telemetry", ""

	if prefix != "" {
		group, stem = prefix, prefix+"."
	}

	tracesHandler := func(_ context.Context, input tracesInput) (diagnostic.List[traceSummary], error) {
		return listTraces(driver, input), nil
	}

	traces := mcp.NewTool(stem+"traces", tracesHandler, diagnostic.ReadOnly, {
		Description: "Recent traces, newest first, filtered by outcome, route, span name, duration, and age",
		Input: validate.Struct[tracesInput]({
			"Status":      validate.String().OneOf(diagnostic.StatusError, diagnostic.StatusOK).Describe("Only traces with this outcome"),
			"Route":       validate.String().Describe("Only traces whose root has this http.route or span name"),
			"Name":        validate.String().Describe("Only traces with a span whose name contains this text"),
			"MinDuration": diagnostic.DurationSchema("Only traces whose root took at least this long, such as 250ms"),
			"Since":       diagnostic.DurationSchema("Only traces that started within this long ago, such as 5m"),
			"Limit":       diagnostic.LimitSchema(defaultTraceLimit),
		}),
		CLI: {
			Group:     group,
			Operation: "traces",
			Summary:   "Traces, logs, and metrics held in memory",
			Role:      "traces",
			Examples: []mcp.Example{
				{
					Description: "Failed traces from the last 5 minutes",
					Input:       jsontext.Value(`{"status":"error","since":"5m"}`),
				},
				{
					Description: "Slow requests",
					Input:       jsontext.Value(`{"min_duration":"500ms"}`),
				},
			},
		},
	})

	traceHandler := func(_ context.Context, input traceInput) (traceView, error) {
		return findTrace(driver, input.ID)
	}

	trace := mcp.NewTool(stem+"trace", traceHandler, diagnostic.ReadOnly, {
		Description: "One trace as a tree of spans with their logs; the ID may be a unique prefix of 8 or more hex digits",
		Input: validate.Struct[traceInput]({
			"ID": traceIDSchema().Required().Describe("traceView ID, or a unique prefix of at least 8 hex digits"),
		}),
		CLI: {
			Group:      group,
			Operation:  "trace",
			Role:       "trace",
			Positional: []string{"id"},
		},
	})

	logsHandler := func(ctx context.Context, input logsInput) (diagnostic.Page[logView], error) {
		return driver.pollLogs(ctx, stem+"logs", input)
	}

	logs := mcp.NewTool(stem+"logs", logsHandler, diagnostic.ReadOnly, {
		Description: "Recent log records, oldest first, with bounded cursor polling",
		Input: validate.Struct[logsInput]({
			"Level":   validate.String().OneOf("debug", "info", "warn", "error").Describe("Only records at or above this level"),
			"TraceID": traceIDSchema().Describe("Only records of this trace, by ID or prefix of at least 8 hex digits"),
			"Since":   diagnostic.DurationSchema("Only records written within this long ago, such as 30s"),
			"Limit":   diagnostic.LimitSchema(defaultLogLimit),
			"Cursor":  validate.String().Describe("Opaque continuation cursor; tail anchors without history"),
			"Wait":    diagnostic.WaitSchema(),
		}),
		CLI: {
			Group:     group,
			Operation: "logs",
			Role:      "logs",
			Cursor:    true,
			Examples: []mcp.Example{
				{
					Description: "Errors of the last 10 minutes",
					Input:       jsontext.Value(`{"level":"error","since":"10m"}`),
				},
			},
		},
	})

	metricsHandler := func(_ context.Context, input metricsInput) (diagnostic.List[metricView], error) {
		return listMetrics(driver, input), nil
	}

	metrics := mcp.NewTool(stem+"metrics", metricsHandler, diagnostic.ReadOnly, {
		Description: "Metric aggregates by instrument",
		Input: validate.Struct[metricsInput]({
			"Name": validate.String().Describe("Only instruments whose name starts with this prefix"),
		}),
		CLI: {
			Group:      group,
			Operation:  "metrics",
			Role:       "metrics",
			Positional: []string{"name"},
			Examples: []mcp.Example{
				{
					Description: "HTTP server metrics",
					Input:       jsontext.Value(`{"name":"http.server"}`),
				},
			},
		},
	})

	return []mcp.Tool{traces, trace, logs, metrics}
}
