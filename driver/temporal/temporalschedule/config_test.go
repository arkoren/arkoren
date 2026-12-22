package temporalschedule

import (
	"testing"
	"time"

	host "arkoren.dev/driver/temporal"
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

// TestSchedulerDefaults verifies omitted settings select the documented prefix,
// run bound and catch-up window, and that a negative bound never disables them.
func TestSchedulerDefaults(t *testing.T) {
	t.Parallel()

	for _, layers := range [][]Options{
		nil,
		{
			{
				MaxRunTime:    -time.Second,
				CatchupWindow: -time.Second,
			},
		},
	} {
		component, err := New(host.New(), layers...)

		if err != nil {
			t.Fatal(err)
		}

		if component.config.Prefix != "arkoren" || component.config.MaxRunTime != time.Hour || component.config.CatchupWindow != time.Minute {
			t.Fatalf("default settings = %+v", component.config)
		}
	}
}
