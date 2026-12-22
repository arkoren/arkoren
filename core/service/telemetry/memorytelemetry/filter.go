package memorytelemetry

import (
	"log/slog"
	"math"
	"strings"
	"time"
)

// logFilter is the set of conditions shared by history and continuation calls
// of the logs tool. Its cutoff remains fixed during one bounded poll.
type logFilter struct {
	// minLevel is the lowest severity kept; math.MinInt keeps all.
	minLevel slog.Level

	// tracePrefix is a lowercase hex trace ID or prefix; empty keeps all.
	tracePrefix string

	// cutoff is the oldest time kept; zero keeps all.
	cutoff time.Time
}

// newLogFilter builds the filter of input; since is relative to now.
func newLogFilter(input logsInput, now time.Time) logFilter {
	filter := logFilter{
		minLevel:    slog.Level(math.MinInt),
		tracePrefix: strings.ToLower(input.TraceID),
	}

	switch input.Level {
	case "debug":
		filter.minLevel = slog.LevelDebug
	case "info":
		filter.minLevel = slog.LevelInfo
	case "warn":
		filter.minLevel = slog.LevelWarn
	case "error":
		filter.minLevel = slog.LevelError
	}

	if input.Since > 0 {
		filter.cutoff = now.Add(-input.Since.Std())
	}

	return filter
}

// matches reports whether log passes the filter.
func (filter logFilter) matches(log Log) bool {
	if log.Level < filter.minLevel || log.Time.Before(filter.cutoff) {
		return false
	}

	return filter.tracePrefix == "" ||
		(log.Context.IsValid() && strings.HasPrefix(log.Context.TraceID.String(), filter.tracePrefix))
}
