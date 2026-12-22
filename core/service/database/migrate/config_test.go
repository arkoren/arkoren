package migrate

import (
	"encoding/json/v2"
	"testing"
)

// TestOutOfOrderJSONUsesStrings makes migration configuration independent of
// the declaration order of the available policies.
func TestOutOfOrderJSONUsesStrings(t *testing.T) {
	t.Parallel()

	data, err := json.Marshal([]OutOfOrder{"", OutOfOrderWarn, OutOfOrderAllow, OutOfOrderError})

	if err != nil {
		t.Fatal(err)
	}

	if string(data) != `["","warn","allow","error"]` {
		t.Fatalf("policies JSON = %s", data)
	}
}

// TestEmptyOutOfOrderDefaultsToWarn keeps the warning policy when the field is
// omitted or only set to its zero value by a later literal.
func TestEmptyOutOfOrderDefaultsToWarn(t *testing.T) {
	t.Parallel()

	settings := New(nil, {
		OutOfOrder: OutOfOrderAllow,
	}, {
		OutOfOrder: "",
	}).settings

	if settings.OutOfOrder != OutOfOrderAllow || New(nil).settings.OutOfOrder != OutOfOrderWarn {
		t.Fatalf("policy = %q, default = %q", settings.OutOfOrder, New(nil).settings.OutOfOrder)
	}
}

// TestUnknownOutOfOrderPreserved keeps unrecognized policies instead of
// silently substituting a known policy; Up and Status reject them.
func TestUnknownOutOfOrderPreserved(t *testing.T) {
	t.Parallel()

	settings := New(nil, {
		OutOfOrder: "unknown",
	}).settings

	if settings.OutOfOrder != "unknown" {
		t.Fatalf("unknown policy = %q", settings.OutOfOrder)
	}
}
