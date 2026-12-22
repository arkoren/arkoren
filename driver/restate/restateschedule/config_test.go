package restateschedule

import (
	"testing"
	"time"

	host "arkoren.dev/driver/restate"
)

// TestSchedulerLaterLayerReplacesEarlier verifies later literals win field by
// field and an unset field keeps the earlier value.
func TestSchedulerLaterLayerReplacesEarlier(t *testing.T) {
	t.Parallel()

	component, err := New(host.New(), {
		Prefix:     "first",
		MaxRunTime: time.Minute,
	}, {
		Prefix: "application",
	})

	if err != nil {
		t.Fatal(err)
	}

	if component.config.Prefix != "application" || component.config.MaxRunTime != time.Minute {
		t.Fatalf("merged settings = %+v", component.config)
	}
}

// TestSchedulerDefaults verifies omitted settings select the documented prefix
// and one-hour run bound, and that a negative bound keeps its server-default
// meaning instead of the default.
func TestSchedulerDefaults(t *testing.T) {
	t.Parallel()

	component, err := New(host.New())

	if err != nil {
		t.Fatal(err)
	}

	if component.config.Prefix != "arkoren" || component.config.MaxRunTime != time.Hour {
		t.Fatalf("default settings = %+v", component.config)
	}

	negative, err := New(host.New(), {
		MaxRunTime: -time.Second,
	})

	if err != nil {
		t.Fatal(err)
	}

	if negative.config.MaxRunTime >= 0 {
		t.Fatalf("negative MaxRunTime = %v, want it preserved", negative.config.MaxRunTime)
	}
}
