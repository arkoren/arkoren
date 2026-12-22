package awssecret

import (
	"testing"

	"arkoren.dev/core/options"
)

// TestOptionsMergeLayers checks that later non-zero fields replace earlier ones
// and that an empty layer changes nothing, without credentials or network.
func TestOptionsMergeLayers(t *testing.T) {
	t.Parallel()

	settings := options.Merge([]Options{
		{
			Region:   "old",
			Endpoint: "http://localhost:4566",
		},
		{
			Region: "new",
		},
		{},
	})

	if settings.Region != "new" || settings.Endpoint != "http://localhost:4566" {
		t.Fatalf("region = %q, endpoint = %q", settings.Region, settings.Endpoint)
	}
}

// TestOmittedOptionsKeepDefaults checks that omitted options leave the AWS
// default chain in charge.
func TestOmittedOptionsKeepDefaults(t *testing.T) {
	t.Parallel()

	settings := options.Merge[Options](nil)

	if settings.Region != "" || settings.Endpoint != "" || settings.Credentials != nil {
		t.Fatal("defaults changed")
	}
}
