package meilisearchsearch_test

import (
	"fmt"
	"strings"
	"testing"

	"arkoren.dev/driver/meilisearch/meilisearchsearch"
)

// TestOptionsNeverPrintsTheAPIKey checks the redaction of every way a Options
// is formatted.
func TestOptionsNeverPrintsTheAPIKey(t *testing.T) {
	t.Parallel()

	settings := meilisearchsearch.Options{
		APIKey:      "s3cret",
		IndexPrefix: "p_",
	}

	for _, text := range []string{
		fmt.Sprint(settings),
		fmt.Sprintf("%+v", settings),
		fmt.Sprintf("%#v", settings),
		settings.LogValue().String(),
	} {
		if strings.Contains(text, "s3cret") || !strings.Contains(text, "[REDACTED]") || !strings.Contains(text, "p_") {
			t.Errorf("formatted settings = %q, want the key redacted and the prefix shown", text)
		}
	}
}
