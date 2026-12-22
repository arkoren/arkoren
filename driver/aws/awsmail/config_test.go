package awsmail

import (
	"testing"

	"arkoren.dev/core/options"
)

// TestMailOptionsMergeLayers checks that a later non-zero region replaces an
// earlier one and that an empty layer keeps it, without touching credentials or
// the network.
func TestMailOptionsMergeLayers(t *testing.T) {
	t.Parallel()

	settings := options.Merge([]Options{
		{
			Region: "old",
		},
		{
			Region: "new",
		},
		{},
	})

	if settings.Region != "new" {
		t.Fatalf("region = %q, want new", settings.Region)
	}
}

// TestMailOmittedOptionsKeepDefaultChain verifies an omitted region stays empty
// so the AWS default chain decides.
func TestMailOmittedOptionsKeepDefaultChain(t *testing.T) {
	t.Parallel()

	if options.Merge[Options](nil).Region != "" {
		t.Fatal("default region changed")
	}
}
