package gcpcaptcha_test

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"arkoren.dev/driver/gcp/gcpcaptcha"
)

// TestOptionsDoesNotPrintAPIKey verifies fmt and slog never show the API key.
func TestOptionsDoesNotPrintAPIKey(t *testing.T) {
	t.Parallel()

	settings := gcpcaptcha.Options{
		APIKey: "hunter2",
	}
	var logs strings.Builder

	slog.New(slog.NewJSONHandler(&logs, nil)).InfoContext(t.Context(), "settings", "settings", settings)

	output := fmt.Sprintf("%v %+v %#v %s", settings, settings, settings, logs.String())

	if strings.Contains(output, "hunter2") || !strings.Contains(output, "[REDACTED]") {
		t.Fatalf("unexpected output: %s", output)
	}
}

// TestOptionsPrintsEmptyAPIKey verifies an unset API key stays empty.
func TestOptionsPrintsEmptyAPIKey(t *testing.T) {
	t.Parallel()

	if strings.Contains(fmt.Sprintf("%+v", gcpcaptcha.Options{}), "[REDACTED]") {
		t.Fatal("empty API key was redacted")
	}
}
