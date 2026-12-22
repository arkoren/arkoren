package gate

import (
	"testing"

	"arkoren.dev/core/event"
)

// TestNewLaterLiteralWins verifies that a later non-zero Events replaces an
// earlier one and that an empty literal changes nothing.
func TestNewLaterLiteralWins(t *testing.T) {
	t.Parallel()

	first := event.New()
	second := event.New()

	if got := New(Options{
		Events: first,
	}, Options{
		Events: second,
	}, Options{}).config.Events; got != second {
		t.Fatalf("events = %p, want the later bus %p", got, second)
	}
}

// TestNewEmptyLiteralPublishesNothing verifies that a gate without options has
// no event bus.
func TestNewEmptyLiteralPublishesNothing(t *testing.T) {
	t.Parallel()

	if New().config.Events != nil || New({}).config.Events != nil {
		t.Fatal("an empty gate has an event bus")
	}
}
