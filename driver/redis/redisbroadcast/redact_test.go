package redisbroadcast_test

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"arkoren.dev/driver/redis/redisbroadcast"
)

// TestOptionsDoesNotPrintPassword verifies fmt and slog never show the password.
func TestOptionsDoesNotPrintPassword(t *testing.T) {
	t.Parallel()

	settings := redisbroadcast.Options{
		Password: "hunter2",
	}
	var logs strings.Builder

	slog.New(slog.NewJSONHandler(&logs, nil)).InfoContext(t.Context(), "settings", "settings", settings)

	output := fmt.Sprintf("%v %+v %#v %s", settings, settings, settings, logs.String())

	if strings.Contains(output, "hunter2") || !strings.Contains(output, "[REDACTED]") {
		t.Fatalf("unexpected output: %s", output)
	}
}

// TestOptionsPrintsEmptyPassword verifies an unset password stays empty.
func TestOptionsPrintsEmptyPassword(t *testing.T) {
	t.Parallel()

	if strings.Contains(fmt.Sprintf("%+v", redisbroadcast.Options{}), "[REDACTED]") {
		t.Fatal("empty password was redacted")
	}
}
