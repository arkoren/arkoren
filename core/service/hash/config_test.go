package hash_test

import (
	"testing"

	"arkoren.dev/core/service/hash"
	"arkoren.dev/core/service/telemetry"
	"arkoren.dev/core/service/telemetry/telemetrytest"
)

// TestHashLaterLiteralReplacesTelemetry checks that the last non-zero literal
// selects the telemetry service.
func TestHashLaterLiteralReplacesTelemetry(t *testing.T) {
	t.Parallel()

	fake := telemetrytest.New()
	hasher := hash.New(&driver{needsRehash: true}, {
		Telemetry: telemetry.New(nil),
	}, {
		Telemetry: fake.Telemetry(t),
	}, {})

	if !hasher.NeedsRehash(nil) {
		t.Fatal("rehash behavior changed")
	}

	fake.AssertCounter(t, "arkoren.hash.operations", 1, telemetry.String("arkoren.hash.outcome", "rehash_needed"))
}

// TestHashWithoutOptionsKeepsDriverBehavior checks that no literal is needed.
func TestHashWithoutOptionsKeepsDriverBehavior(t *testing.T) {
	t.Parallel()

	if hash.New(identity{}).NeedsRehash(nil) {
		t.Fatal("construction changed driver behavior")
	}
}
