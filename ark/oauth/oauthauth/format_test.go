package oauthauth

import (
	"fmt"
	"strings"
	"testing"
)

// TestOwnedClientFormattingRedactsCredentials covers the client returned by
// New, not arbitrary caller-supplied native clients or captured functions.
func TestOwnedClientFormattingRedactsCredentials(t *testing.T) {
	t.Parallel()

	client, err := New(GitHub(), testCipher(t), "cid", {
		ClientSecret: "synthetic-owned-secret",
	})

	if err != nil {
		t.Fatal(err)
	}

	for _, format := range []string{"%v", "%+v", "%#v"} {
		if got := fmt.Sprintf(format, client); got != "[REDACTED OAuth client]" {
			t.Fatalf("owned client not redacted for %s", format)
		}
	}
}

// TestOptionsFormattingRedactsCredentials protects the options literal a caller
// keeps after construction, whether it is formatted as a value or a pointer.
func TestOptionsFormattingRedactsCredentials(t *testing.T) {
	t.Parallel()

	settings := Options{
		ClientSecret: "synthetic-owned-secret",
	}

	for _, value := range []any{settings, &settings} {
		for _, format := range []string{"%v", "%+v", "%#v"} {
			if got := fmt.Sprintf(format, value); strings.Contains(got, "synthetic-owned-secret") {
				t.Fatalf("options not redacted for %s: %s", format, got)
			}
		}
	}
}
