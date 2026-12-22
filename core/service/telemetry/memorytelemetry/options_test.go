package memorytelemetry_test

import (
	"log/slog"
	"testing"

	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/memorytelemetry"
)

// TestLaterLiteralReplacesCapacities checks that each non-zero field of a later
// literal wins and live span, log and series limits follow the merged value.
func TestLaterLiteralReplacesCapacities(t *testing.T) {
	t.Parallel()

	driver, facade := start(t, {
		MaxSpans:  9,
		MaxLogs:   9,
		MaxSeries: 9,
	}, {
		MaxSpans:  2,
		MaxLogs:   2,
		MaxSeries: 2,
	})

	logger := slog.New(facade.Handler(slog.DiscardHandler))
	counter := facade.Meter("test").Counter("count", {
		Keys: {
			"key",
		},
	})

	for _, value := range []string{"a", "b", "c"} {
		_, span := facade.Tracer("test").Start(t.Context(), "work")
		span.End()
		logger.InfoContext(t.Context(), "record")
		counter.Add(t.Context(), 1, telemetry.String("key", value))
	}

	if len(driver.Spans()) != 2 || len(driver.Logs()) != 2 {
		t.Fatalf("spans=%d, logs=%d", len(driver.Spans()), len(driver.Logs()))
	}

	if len(driver.Metrics()[0].Points) != 2 {
		t.Fatalf("metrics=%v", driver.Metrics())
	}
}

// TestZeroCapacitiesSelectDefaults checks that omitted fields and an empty
// literal keep the default retention instead of disabling recording.
func TestZeroCapacitiesSelectDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]memorytelemetry.Options{
		nil,
		{},
		{
			{},
		},
		{
			{
				MaxLogs: 1,
			},
		},
	} {
		driver, facade := start(t, layers...)
		_, span := facade.Tracer("test").Start(t.Context(), "work")
		span.End()

		if len(driver.Spans()) != 1 {
			t.Fatal("zero MaxSpans disabled default span retention")
		}
	}
}

// TestNegativeCapacitiesKeepNothing checks that -1 disables each kind of
// retention while IDs are still generated and recording stays safe.
func TestNegativeCapacitiesKeepNothing(t *testing.T) {
	t.Parallel()

	driver, facade := start(t, {
		MaxSpans:  -1,
		MaxLogs:   -1,
		MaxSeries: -1,
	})
	_, span := facade.Tracer("test").Start(t.Context(), "work")
	span.End()
	slog.New(facade.Handler(slog.DiscardHandler)).InfoContext(t.Context(), "record")
	facade.Meter("test").Counter("count").Add(t.Context(), 1)

	if len(driver.Spans()) != 0 || len(driver.Logs()) != 0 {
		t.Fatalf("spans=%d, logs=%d", len(driver.Spans()), len(driver.Logs()))
	}

	for _, metric := range driver.Metrics() {
		if len(metric.Points) != 0 {
			t.Fatalf("metric kept points: %v", metric)
		}
	}
}

// TestCapacityLiteralIsCopied checks that editing a literal after New cannot
// resize the published driver.
func TestCapacityLiteralIsCopied(t *testing.T) {
	t.Parallel()

	limits := memorytelemetry.Options{
		MaxSpans: 1,
	}
	driver, facade := start(t, limits)
	limits.MaxSpans = 5

	for range 3 {
		_, span := facade.Tracer("test").Start(t.Context(), "work")
		span.End()
	}

	if len(driver.Spans()) != 1 {
		t.Fatalf("spans=%d, want 1", len(driver.Spans()))
	}
}
