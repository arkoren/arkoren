package gcpsecret

import "testing"

// TestLaterLayerProjectWins checks that the last non-zero Project replaces an
// earlier one and that an empty later layer keeps it.
func TestLaterLayerProjectWins(t *testing.T) {
	t.Parallel()

	driver := NewFrom(nil, {
		Project: "old",
	}, {
		Project: "new",
	}, {})

	if driver.project != "new" {
		t.Fatalf("project = %q, want new", driver.project)
	}
}

// TestOmittedOptionsLeaveProjectEmpty checks the default: no layers, or empty
// ones, require fully qualified names without creating a gRPC client.
func TestOmittedOptionsLeaveProjectEmpty(t *testing.T) {
	t.Parallel()

	if NewFrom(nil).project != "" || NewFrom(nil, {}).project != "" {
		t.Fatal("default project changed")
	}
}
