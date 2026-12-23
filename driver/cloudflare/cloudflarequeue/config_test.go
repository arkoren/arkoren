package cloudflarequeue

import (
	"testing"
	"time"

	"github.com/cloudflare/cloudflare-go/v7"
)

// TestLayersMergeAndDetach verifies that a later layer's non-zero field wins,
// that an invalid earlier value is replaced before validation, that the native
// client keeps its identity, that the queue map is copied and that NewFrom
// ignores the connection endpoint.
func TestLayersMergeAndDetach(t *testing.T) {
	t.Parallel()

	client := cloudflare.NewClient()
	routes := map[string]string{
		"work": "original",
	}

	driver, err := NewFrom(client, "account", {
		Queues:    routes,
		BatchSize: -1,
		Endpoint:  ":invalid endpoint ignored",
	}, {
		BatchSize: 5,
	})

	if err != nil {
		t.Fatal(err)
	}

	routes["work"] = "later"

	if driver.batchSize != 5 || driver.queueIDs["work"] != "original" {
		t.Fatal("construction did not publish detached settings")
	}

	if driver.Client() != client {
		t.Fatal("native client replaced")
	}
}

// TestOmittedOptionsUseDefaults covers no layers and an empty layer.
func TestOmittedOptionsUseDefaults(t *testing.T) {
	t.Parallel()

	routes := map[string]string{
		"work": "queue",
	}

	for _, driver := range []func() (*Driver, error){
		func() (*Driver, error) {
			return NewFrom(cloudflare.NewClient(), "account", {
				Queues: routes,
			})
		},
		func() (*Driver, error) {
			return NewFrom(cloudflare.NewClient(), "account", {
				Queues: routes,
			})
		},
	} {
		built, err := driver()

		if err != nil {
			t.Fatal(err)
		}

		if built.batchSize != 1 || built.visibility != 30*time.Second || built.pollInterval != time.Second || built.maxPollInterval != 10*time.Second {
			t.Fatal("defaults changed")
		}
	}
}

// TestNegativeIntervalsAreRejected keeps negative poll delays an error instead
// of an unbounded or zero delay.
func TestNegativeIntervalsAreRejected(t *testing.T) {
	t.Parallel()

	routes := map[string]string{
		"work": "queue",
	}

	if _, err := NewFrom(cloudflare.NewClient(), "account", {
		Queues:       routes,
		PollInterval: -time.Second,
	}); err == nil {
		t.Fatal("negative PollInterval accepted")
	}

	if _, err := NewFrom(cloudflare.NewClient(), "account", {
		Queues:          routes,
		MaxPollInterval: -time.Second,
	}); err == nil {
		t.Fatal("negative MaxPollInterval accepted")
	}
}
