package natsqueue

import (
	"errors"
	"testing"

	"arkoren.dev/core/service/queue"
)

// TestDispatchBeforeStartReturnsErrNotStarted verifies that an unstarted
// driver refuses to dispatch.
func TestDispatchBeforeStartReturnsErrNotStarted(t *testing.T) {
	driver, err := New("s", map[string]Queue{
		"work": {
			Subject: "s.work",
			Durable: "work",
		},
	}, {
		URLs: {
			"nats://localhost:1",
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	err = driver.Dispatch(t.Context(), queue.Message{
		ID:    "1",
		Name:  "x",
		Queue: "work",
	})

	if !errors.Is(err, ErrNotStarted) {
		t.Fatalf("got %v, want ErrNotStarted", err)
	}
}
