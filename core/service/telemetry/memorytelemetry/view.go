package memorytelemetry

import (
	"log/slog"
	"strings"
	"time"

	"arkoren.dev/core/internal/diagnostic"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/foundation/validate"
)

// traceSummary is one item of the traces operation: a
// trace reduced to what is needed to decide whether to open it.
type traceSummary struct {
	// TraceID is the 32-hex trace ID.
	TraceID string `json:"trace_id"`

	// Name is the name of the root span: the span whose parent is not among
	// the recorded spans of the trace.
	Name string `json:"name"`

	// Start is when the earliest span started.
	Start time.Time `json:"start"`

	// DurationMS is the root span's duration in milliseconds.
	DurationMS float64 `json:"duration_ms"`

	// SpanCount is the number of recorded spans.
	SpanCount int `json:"span_count"`

	// ErrorCount is the number of spans that ended with an error.
	ErrorCount int `json:"error_count"`

	// Status is error when ErrorCount is positive, otherwise ok.
	Status string `json:"status"`

	// HTTPStatus is the root span's http.response.status_code attribute;
	// omitted when absent.
	HTTPStatus int `json:"http_status,omitzero"`

	// ErrorType is the error.type attribute of the first errored span in
	// start order; omitted when absent.
	ErrorType string `json:"error_type,omitzero"`
}

// traceView is the output of the trace operation: the
// spans of one trace as a tree, with each log record attached to the span it
// was written in.
type traceView struct {
	// TraceID is the 32-hex trace ID.
	TraceID string `json:"trace_id"`

	// Roots are the spans whose parent is not among the recorded spans,
	// ordered by start; never null. There is usually one. There are several
	// when the trace entered the process more than once (each entry has a
	// remote parent) or when the ring evicted a middle span, and the first
	// is the root the summary uses.
	Roots []spanView `json:"roots"`

	// OrphanLogs are the trace's log records whose span is not among the
	// recorded spans, oldest first; omitted when there are none.
	OrphanLogs []logView `json:"orphan_logs,omitempty"`
}

// spanView is one finished span with its logs and child spans.
type spanView struct {
	// SpanID is the 16-hex span ID.
	SpanID string `json:"span_id"`

	// ParentID is the parent span's ID whenever that span ID is nonzero,
	// including when that parent is a node above this one. It is omitted for
	// a root with no parent; remote and evicted parents retain their IDs.
	ParentID string `json:"parent_id,omitzero"`

	// Name is the span name.
	Name string `json:"name"`

	// Kind is "internal", "server", "client", "producer", or "consumer".
	Kind string `json:"kind"`

	// Scope is the instrumentation scope that started the span.
	Scope string `json:"scope"`

	// Status is unset, ok, or error.
	Status string `json:"status"`

	// StatusDescription explains an error status.
	StatusDescription string `json:"status_description,omitzero"`

	// Start is when the span started.
	Start time.Time `json:"start"`

	// DurationMS is the span duration in milliseconds.
	DurationMS float64 `json:"duration_ms"`

	// Attrs are the span attributes; omitted when there are none.
	Attrs map[string]any `json:"attrs,omitempty"`

	// Events are the span events in order; recorded errors are "exception".
	// Omitted when there are none.
	Events []spanEventView `json:"events,omitempty"`

	// Logs are the log records written inside this span, oldest first;
	// omitted when there are none.
	Logs []logView `json:"logs,omitempty"`

	// Children are the spans started inside this one, ordered by start;
	// omitted when there are none.
	Children []spanView `json:"children,omitempty"`
}

// spanEventView is a timestamped annotation on a [spanView].
type spanEventView struct {
	// Name is the event name.
	Name string `json:"name"`

	// Time is when the event was recorded.
	Time time.Time `json:"time"`

	// Attrs are the event attributes; omitted when there are none.
	Attrs map[string]any `json:"attrs,omitempty"`
}

// logView is one log record. It is the item of the
// logs operation and its cursor pages, and appears inside a [traceView].
type logView struct {
	// Time is the record time.
	Time time.Time `json:"time"`

	// Level is "debug", "info", "warn", or "error".
	Level string `json:"level"`

	// Message is the log message.
	Message string `json:"message"`

	// TraceID is the trace the record was logged in; omitted outside a span.
	TraceID string `json:"trace_id,omitzero"`

	// SpanID is the span the record was logged in; it joins [spanView.SpanID].
	SpanID string `json:"span_id,omitzero"`

	// Attrs are the record attributes; omitted when there are none.
	Attrs map[string]any `json:"attrs,omitempty"`
}

// metricView is one instrument and its aggregates.
type metricView struct {
	// Scope is the instrumentation scope of the meter.
	Scope string `json:"scope"`

	// Name is the instrument name.
	Name string `json:"name"`

	// Description is the help text.
	Description string `json:"description,omitzero"`

	// Unit is the UCUM unit.
	Unit string `json:"unit,omitzero"`

	// Kind is "counter", "up_down_counter", "histogram", or "gauge".
	Kind string `json:"kind"`

	// Keys are the label keys of the instrument; each point's Labels holds one
	// value per key.
	Keys []string `json:"keys"`

	// Points are the aggregates, one per label combination.
	Points []pointView `json:"points"`
}

// pointView is the aggregate of one label combination of a [metricView].
type pointView struct {
	// Labels maps each label key of the metric to this point's value; omitted
	// for an instrument without labels.
	Labels map[string]string `json:"labels,omitempty"`

	// Count is the number of recordings.
	Count uint64 `json:"count"`

	// Sum is the total of recorded values.
	Sum float64 `json:"sum"`

	// Last is the most recent value, which is the value of a gauge.
	Last float64 `json:"last"`
}

// tracesInput is the input of the traces operation.
type tracesInput struct {
	// Status filters traces by their summarized status; empty accepts any status.
	Status string `json:"status,omitzero"`
	// Route matches the root's HTTP route attribute or its exact span name.
	Route string `json:"route,omitzero"`
	// Name selects traces containing the requested span-name substring.
	Name string `json:"name,omitzero"`
	// MinDuration excludes traces shorter than this duration; zero has no minimum.
	MinDuration validate.Duration `json:"min_duration,omitzero"`
	// Since restricts trace age relative to the operation's current time.
	Since validate.Duration `json:"since,omitzero"`
	// Limit caps the newest-first results; zero selects the default trace limit.
	Limit int `json:"limit,omitzero"`
}

// traceInput is the input of the trace operation.
type traceInput struct {
	// ID is a full hexadecimal trace ID or a uniquely matching prefix.
	ID string `json:"id"`
}

// logsInput is the input of the logs operation.
type logsInput struct {
	// Level sets the minimum severity; empty leaves all levels eligible.
	Level string `json:"level,omitzero"`
	// TraceID restricts records to the supplied hexadecimal trace ID.
	TraceID string `json:"trace_id,omitzero"`
	// Since restricts record age relative to the operation's current time.
	Since validate.Duration `json:"since,omitzero"`
	// Limit caps snapshot results; zero selects the default log limit.
	Limit int `json:"limit,omitzero"`
	// Cursor selects a history snapshot, tail anchor, or bounded continuation.
	Cursor string `json:"cursor,omitzero"`
	// Wait bounds an idle continuation call to at most 25 seconds.
	Wait validate.Duration `json:"wait,omitzero"`
}

// metricsInput is the input of the metrics operation.
type metricsInput struct {
	// Name is an optional instrument-name prefix used to filter aggregates.
	Name string `json:"name,omitzero"`
}

// traceIDSchema is the schema of a trace ID or prefix of one: 8 to 32 hex
// digits.
func traceIDSchema() validate.StringSchema[string] {
	return validate.String().Min(8).Max(32).Regex(hexPattern)
}

// listMetrics answers the metrics operation, filtered by instrument name
// prefix.
func listMetrics(driver *Driver, input metricsInput) diagnostic.List[metricView] {
	items := []metricView{}

	for _, metric := range driver.Metrics() {
		if !strings.HasPrefix(metric.Name, input.Name) {
			continue
		}

		wire := metricView{
			Scope:       metric.Scope,
			Name:        metric.Name,
			Description: metric.Description,
			Unit:        metric.Unit,
			Kind:        instrumentKindName(metric.Kind),
			Keys:        metric.Keys,
			Points:      make([]pointView, 0, len(metric.Points)),
		}

		for _, point := range metric.Points {
			labels := make(map[string]string, len(metric.Keys))

			for index, key := range metric.Keys {
				labels[key] = point.Values[index]
			}

			wire.Points = append(wire.Points, pointView{Labels: labels, Count: point.Count, Sum: point.Sum, Last: point.Last})
		}

		items = append(items, wire)
	}

	return diagnostic.List[metricView]{Items: items}
}

// logRecord converts a ring entry to its wire form.
func logRecord(log Log) logView {
	record := logView{
		Time:    log.Time,
		Level:   levelName(log.Level),
		Message: log.Message,
		Attrs:   attrMap(log.Attrs),
	}

	if log.Context.IsValid() {
		record.TraceID, record.SpanID = log.Context.TraceID.String(), log.Context.SpanID.String()
	}

	return record
}

// levelName maps a slog level to the nearest of debug, info, warn, and error
// at or below it.
func levelName(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "error"
	case level >= slog.LevelWarn:
		return "warn"
	case level >= slog.LevelInfo:
		return "info"
	default:
		return "debug"
	}
}

// attrMap converts attributes to a map for the wire. A repeated key keeps its
// last value. The result is never nil.
func attrMap(attrs []telemetry.Attr) map[string]any {
	values := make(map[string]any, len(attrs))

	for _, attr := range attrs {
		values[attr.Key()] = attr.Value()
	}

	return values
}

// spanKindName names a span kind in lowercase.
func spanKindName(kind telemetry.SpanKind) string {
	switch kind {
	case telemetry.Server:
		return "server"
	case telemetry.Client:
		return "client"
	case telemetry.Producer:
		return "producer"
	case telemetry.Consumer:
		return "consumer"
	default:
		return "internal"
	}
}

// spanStatusName names a span status code.
func spanStatusName(status telemetry.StatusCode) string {
	switch status {
	case telemetry.OK:
		return diagnostic.StatusOK
	case telemetry.Error:
		return diagnostic.StatusError
	default:
		return diagnostic.StatusUnset
	}
}

// instrumentKindName names an instrument kind in snake case.
func instrumentKindName(kind telemetry.InstrumentKind) string {
	switch kind {
	case telemetry.CounterKind:
		return "counter"
	case telemetry.UpDownCounterKind:
		return "up_down_counter"
	case telemetry.HistogramKind:
		return "histogram"
	default:
		return "gauge"
	}
}
