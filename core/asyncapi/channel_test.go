package asyncapi_test

import (
	"bytes"
	"strings"
	"testing"

	"arkoren.dev/core/asyncapi"
)

// TestDocumentUnsafeID rejects IDs that cannot appear unescaped in references.
func TestDocumentUnsafeID(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events/unsafe": {
				Address: "events",
			},
		},
	})

	if _, err := document.JSON(); err == nil {
		t.Fatal("unsafe id accepted")
	}
}

// TestChannelRequiresExplicitServers prevents a root endpoint from implying a
// connection for channels that never selected it.
func TestChannelRequiresExplicitServers(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"main": {
				Host:     "broker.example:9092",
				Protocol: "kafka",
			},
		},
		Channels: {
			"events": {
				Address: "events",
			},
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "server selection") {
		t.Fatalf("expected explicit selection error, got %v", err)
	}
}

// TestChannelUnknownAddress exports null rather than an empty broker address.
func TestChannelUnknownAddress(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte(`"address":null`)) {
		t.Fatalf("unknown address not null: %s", data)
	}
}

// TestChannelTemplateAddressRejected avoids emitting unresolved parameters.
func TestChannelTemplateAddressRejected(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events.{tenant}",
			},
		},
	})

	if _, err := document.JSON(); err == nil {
		t.Fatal("templated address accepted")
	}
}

// TestChannelDuplicateServerSelection rejects a server listed twice.
func TestChannelDuplicateServerSelection(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"main": {
				Host:     "broker.example:9092",
				Protocol: "kafka",
			},
		},
		Channels: {
			"events": {
				Address: "events",
				Servers: {
					"main",
					"main",
				},
			},
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate server reference, got %v", err)
	}
}

// TestAnnotationLikeChannelIDsRejectMissingServers checks every declared
// channel's explicit server selections, regardless of its ID's spelling.
func TestAnnotationLikeChannelIDsRejectMissingServers(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Servers: {
				"main": {
					Host:     "broker.example:9092",
					Protocol: "kafka",
				},
			},
			Channels: {
				id: {
					Address: "events",
					Servers: {
						id,
					},
				},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/servers/"+id) {
			t.Fatalf("channel %q: expected missing server, got %v", id, err)
		}
	}
}
