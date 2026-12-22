package oteltelemetry

import (
	"fmt"
	"strings"
	"testing"
)

// TestOptionsFormattingRedactsHeaderValues checks every formatting path hides an
// exporter credential while keeping header names and the stored value intact.
func TestOptionsFormattingRedactsHeaderValues(t *testing.T) {
	t.Parallel()

	record := Options{
		Endpoint: "collector:4318",
		Headers: map[string]string{
			"Authorization": "Bearer synthetic-marker",
		},
	}

	for name, text := range map[string]string{
		"String":   record.String(),
		"GoString": record.GoString(),
		"LogValue": record.LogValue().String(),
		"%v":       fmt.Sprintf("%v", record),
		"%+v":      fmt.Sprintf("%+v", record),
		"%#v":      fmt.Sprintf("%#v", record),
	} {
		if strings.Contains(text, "synthetic-marker") {
			t.Errorf("%s leaked the header value: %s", name, text)
		}

		if !strings.Contains(text, "[REDACTED]") || !strings.Contains(text, "Authorization") {
			t.Errorf("%s did not show the redacted header: %s", name, text)
		}
	}

	if record.Headers["Authorization"] != "Bearer synthetic-marker" {
		t.Fatal("redaction changed the stored header")
	}
}

// TestDriverFormattingHidesHeaders checks a driver prints only its type label,
// because fmt would otherwise reflect into its stored options.
func TestDriverFormattingHidesHeaders(t *testing.T) {
	t.Parallel()

	driver := New(Options{
		Headers: map[string]string{
			"Authorization": "Bearer synthetic-marker",
		},
	})

	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if text := fmt.Sprintf(verb, driver); text != "oteltelemetry.Driver" {
			t.Errorf("%s = %q, want the type label only", verb, text)
		}
	}
}
