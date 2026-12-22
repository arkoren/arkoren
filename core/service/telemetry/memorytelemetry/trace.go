package memorytelemetry

import (
	"slices"
	"strings"
	"time"

	"arkoren.dev/core/internal/diagnostic"
	"arkoren.dev/core/internal/semconv"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/memorytelemetry/internal/tracegroup"
)

// summarizeTrace reduces a retained group to its diagnostic summary.
func summarizeTrace(group *tracegroup.Group, root Span) traceSummary {
	rootDuration := root.End.Sub(root.Start)
	ordered := group.ByStart()
	summary := traceSummary{
		TraceID:    group.ID.String(),
		Name:       root.Name,
		Start:      ordered[0].Start,
		DurationMS: diagnostic.Millis(rootDuration),
		SpanCount:  len(group.Spans),
		Status:     diagnostic.StatusOK,
	}

	for _, span := range ordered {
		if span.Status != telemetry.Error {
			continue
		}

		if summary.ErrorCount == 0 {
			attr, _ := span.Attr(semconv.ErrorType)
			summary.ErrorType = attr.Text()
		}

		summary.ErrorCount++
	}

	if summary.ErrorCount > 0 {
		summary.Status = diagnostic.StatusError
	}

	attr, _ := root.Attr(semconv.HTTPResponseStatusCode)
	summary.HTTPStatus = int(attr.AsInt64())

	return summary
}

// listTraces answers the traces operation: summaries, newest first.
func listTraces(driver *Driver, input tracesInput) diagnostic.List[traceSummary] {
	now := time.Now()

	summaries := []traceSummary{}

	for _, group := range tracegroup.Groups(driver.Spans()) {
		root := group.Root()
		summary := summarizeTrace(group, root)

		if !matchesTraceSummary(summary, input, now) {
			continue
		}

		if !group.Matches(root, input.MinDuration.Std(), input.Route, input.Name) {
			continue
		}

		summaries = append(summaries, summary)
	}

	slices.SortStableFunc(summaries, func(a, b traceSummary) int {
		return b.Start.Compare(a.Start)
	})

	if len(summaries) > input.Limit {
		return diagnostic.List[traceSummary]{
			Items:     summaries[:input.Limit],
			Truncated: true,
		}
	}

	return diagnostic.List[traceSummary]{Items: summaries}
}

// matchesTraceSummary applies outcome and age filters to already computed
// summary metadata; age is measured relative to the beginning of this call.
func matchesTraceSummary(summary traceSummary, input tracesInput, now time.Time) bool {
	if input.Status != "" && summary.Status != input.Status {
		return false
	}

	return input.Since == 0 || !summary.Start.Before(now.Add(-input.Since.Std()))
}

// findTrace answers the trace operation for a full trace ID or a unique prefix
// of one.
func findTrace(driver *Driver, id string) (traceView, error) {
	match, err := lookupTrace(driver.Spans(), id)

	if err != nil {
		return traceView{}, err
	}

	ordered := match.ByStart()
	logsBySpan, orphanLogs := correlateLogs(driver.Logs(), match)
	trace := traceView{
		TraceID:    match.ID.String(),
		Roots:      []spanView{},
		OrphanLogs: orphanLogs,
	}

	// Children of every span, in start order because ordered is.
	childrenOf := map[telemetry.SpanID][]Span{}

	for _, span := range ordered {
		if match.HasParent(span) {
			childrenOf[span.Parent.SpanID] = append(childrenOf[span.Parent.SpanID], span)
		}
	}

	var build func(span Span) spanView
	build = func(span Span) spanView {
		node := spanNode(span)

		if logs := logsBySpan[span.Context.SpanID]; logs != nil {
			node.Logs = logs
		}

		for _, child := range childrenOf[span.Context.SpanID] {
			node.Children = append(node.Children, build(child))
		}

		return node
	}

	for _, span := range ordered {
		if !match.HasParent(span) {
			trace.Roots = append(trace.Roots, build(span))
		}
	}

	return trace, nil
}

// lookupTrace resolves a case-insensitive full ID or unique prefix. Failures
// intentionally reveal no candidate IDs and preserve sentinel error identity.
func lookupTrace(spans []Span, id string) (*tracegroup.Group, error) {
	prefix := strings.ToLower(id)
	var match *tracegroup.Group

	for _, group := range tracegroup.Groups(spans) {
		if !strings.HasPrefix(group.ID.String(), prefix) {
			continue
		}

		if match != nil {
			return nil, ErrAmbiguousTrace
		}

		match = group
	}

	if match == nil {
		return nil, ErrTraceNotFound
	}

	return match, nil
}

// correlateLogs joins retained trace logs to known spans. Records from
// unfinished or evicted spans remain visible as orphans, in capture order.
func correlateLogs(logs []Log, group *tracegroup.Group) (map[telemetry.SpanID][]logView, []logView) {
	known := make(map[telemetry.SpanID]bool, len(group.Spans))

	for _, span := range group.Spans {
		known[span.Context.SpanID] = true
	}

	bySpan := map[telemetry.SpanID][]logView{}
	orphans := []logView{}

	for _, log := range logs {
		if !log.Context.IsValid() || log.Context.TraceID != group.ID {
			continue
		}

		if !known[log.Context.SpanID] {
			orphans = append(orphans, logRecord(log))
			continue
		}

		bySpan[log.Context.SpanID] = append(bySpan[log.Context.SpanID], logRecord(log))
	}

	return bySpan, orphans
}

// spanNode converts a ring span to its diagnostic DTO, without logs and children.
func spanNode(span Span) spanView {
	duration := span.End.Sub(span.Start)
	node := spanView{
		SpanID:            span.Context.SpanID.String(),
		Name:              span.Name,
		Kind:              spanKindName(span.Kind),
		Scope:             span.Scope,
		Status:            spanStatusName(span.Status),
		StatusDescription: span.StatusDescription,
		Start:             span.Start,
		DurationMS:        diagnostic.Millis(duration),
		Attrs:             attrMap(span.Attrs),
		Events:            make([]spanEventView, 0, len(span.Events)),
	}

	if !span.Parent.SpanID.IsZero() {
		node.ParentID = span.Parent.SpanID.String()
	}

	for _, event := range span.Events {
		node.Events = append(node.Events, spanEventView{
			Name:  event.Name,
			Time:  event.Time,
			Attrs: attrMap(event.Attrs),
		})
	}

	return node
}
