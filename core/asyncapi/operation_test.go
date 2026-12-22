package asyncapi_test

import (
	"strings"
	"testing"

	"arkoren.dev/core/asyncapi"
)

// TestOperationRequiresMessages rejects implicit all-message operations.
func TestOperationRequiresMessages(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
			},
		},
		Send: {
			"publish": {
				Channel: "events",
			},
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "messages") {
		t.Fatalf("expected selection error, got %v", err)
	}
}

// TestOperationMissingMessage rejects unresolved channel message references.
func TestOperationMissingMessage(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
			},
		},
		Send: {
			"publish": {
				Channel: "events",
				Messages: {
					"missing",
				},
			},
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "unresolved") {
		t.Fatalf("expected unresolved reference, got %v", err)
	}
}

// TestOperationDuplicateSelection rejects a message selected twice.
func TestOperationDuplicateSelection(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Send: {
			"publish": {
				Channel: "events",
				Messages: {
					"event",
					"event",
				},
			},
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("expected duplicate reference, got %v", err)
	}
}

// TestOperationIDSharedBetweenSendAndReceive rejects one ID in both maps, which
// would otherwise silently drop one of the two operations.
func TestOperationIDSharedBetweenSendAndReceive(t *testing.T) {
	t.Parallel()

	operation := asyncapi.Operation{
		Channel: "events",
		Messages: {
			"event",
		},
	}
	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
				Messages: {
					"event": {
						Payload: asyncapi.RawSchema(`true`),
					},
				},
			},
		},
		Send: {
			"both": operation,
		},
		Receive: {
			"both": operation,
		},
	})

	if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "duplicate operations id") {
		t.Fatalf("expected duplicate operation, got %v", err)
	}
}

// TestAnnotationLikeGraphIDsAllowForwardReferences proves collection keys are
// identities, not semantic fields to skip. All graph levels use each spelling.
func TestAnnotationLikeGraphIDsAllowForwardReferences(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Send: {
				id: {
					Channel: id,
					Messages: {
						id,
					},
					Security: {
						id,
					},
				},
			},
			Channels: {
				id: {
					Address: "events",
					Servers: {
						id,
					},
					Messages: {
						id: {
							Payload: asyncapi.RawSchema(`true`),
						},
					},
				},
			},
			Servers: {
				id: {
					Host:     "broker.example:9092",
					Protocol: "kafka",
					Security: {
						id,
					},
				},
			},
			SecuritySchemes: {
				id: asyncapi.RawObject(`{"type":"userPassword"}`),
			},
		})

		if _, err := document.JSON(); err != nil {
			t.Fatalf("id %q: %v", id, err)
		}
	}
}

// TestAnnotationLikeOperationIDsRejectMissingChannels covers the former walker
// bypass: an operation ID never suppresses validation of its channel edge.
func TestAnnotationLikeOperationIDsRejectMissingChannels(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Send: {
				id: {
					Channel: "missing",
					Messages: {
						"missing",
					},
				},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/channels/missing") {
			t.Fatalf("operation %q: expected missing channel, got %v", id, err)
		}
	}
}

// TestAnnotationLikeOperationIDsRejectMissingMessages checks message membership
// even when the containing operation ID resembles an annotation field.
func TestAnnotationLikeOperationIDsRejectMissingMessages(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Channels: {
				"events": {
					Address: "events",
				},
			},
			Send: {
				id: {
					Channel: "events",
					Messages: {
						id,
					},
				},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/channels/events/messages/"+id) {
			t.Fatalf("operation %q: expected missing message, got %v", id, err)
		}
	}
}

// TestAnnotationLikeOperationIDsRejectMissingSecurity checks the operation's
// independent security edge rather than relying on a generic object walk.
func TestAnnotationLikeOperationIDsRejectMissingSecurity(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Channels: {
				"events": {
					Address: "events",
					Messages: {
						"event": {
							Payload: asyncapi.RawSchema(`true`),
						},
					},
				},
			},
			Send: {
				id: {
					Channel: "events",
					Messages: {
						"event",
					},
					Security: {
						id,
					},
				},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/components/securitySchemes/"+id) {
			t.Fatalf("operation %q: expected missing security scheme, got %v", id, err)
		}
	}
}
