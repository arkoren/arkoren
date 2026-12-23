package memoryworkflow_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"arkoren.dev/core/service/workflow"
	"arkoren.dev/core/service/workflow/memoryworkflow"
)

// logsOf runs one workflow on a driver built with layers and returns what the
// run logged.
func logsOf(t *testing.T, logs *bytes.Buffer, layers ...memoryworkflow.Options) string {
	t.Helper()

	loggerOwner := func(ctx *workflow.Context, input string) (string, error) {
		ctx.Logger().InfoContext(context.Background(), "selected logger")

		return input, nil
	}

	w := workflow.New("logger-owner", loggerOwner, {
		MaxDuration: time.Minute,
	})

	registry, err := workflow.Handlers(w)

	if err != nil {
		t.Fatal(err)
	}

	driver := memoryworkflow.New(registry, layers...)

	run, err := workflow.NewClient(driver).Start(t.Context(), w, "run-1", "input")

	if err != nil {
		t.Fatal(err)
	}

	if _, err := run.Result(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := driver.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}

	return logs.String()
}

// TestLoggerSelectedByLiteral verifies the Logger field reaches the run
// through a real in-process run, without real-time waits.
func TestLoggerSelectedByLiteral(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	got := logsOf(t, &logs, memoryworkflow.Options{
		Logger: slog.New(slog.NewTextHandler(&logs, nil)),
	})

	if !strings.Contains(got, "selected logger") {
		t.Fatalf("selected logger lost: %s", got)
	}
}

// TestLoggerLaterLiteralWins verifies that a later literal replaces the
// logger of an earlier one and that a nil logger keeps the earlier one.
func TestLoggerLaterLiteralWins(t *testing.T) {
	t.Parallel()

	var first, second bytes.Buffer

	got := logsOf(t, &second, memoryworkflow.Options{
		Logger: slog.New(slog.NewTextHandler(&first, nil)),
	}, memoryworkflow.Options{
		Logger: slog.New(slog.NewTextHandler(&second, nil)),
	}, memoryworkflow.Options{})

	if !strings.Contains(got, "selected logger") || first.Len() != 0 {
		t.Fatalf("first=%q second=%q", first.String(), got)
	}
}

// TestConstructionEmptyLayers preserves empty-registry and default-logger
// behavior for omitted layers and an empty literal.
func TestConstructionEmptyLayers(t *testing.T) {
	t.Parallel()

	for _, driver := range []*memoryworkflow.Driver{
		memoryworkflow.New(nil),
		memoryworkflow.New(nil, memoryworkflow.Options{}),
	} {
		if err := driver.Stop(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}
