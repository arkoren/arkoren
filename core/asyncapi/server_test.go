package asyncapi_test

import (
	"bytes"
	"strings"
	"testing"

	"arkoren.dev/core/asyncapi"
)

// TestServerCredentialsRejected prevents credentials from appearing in public
// documentation. Diagnostics do not echo the credential-bearing host.
func TestServerCredentialsRejected(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"main": {
				Host:     "user:secret@broker.example:9092",
				Protocol: "kafka",
			},
		},
	})

	_, err := document.JSON()

	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected credential-free diagnostic, got %v", err)
	}
}

// TestServerIPv6Host accepts bracketed IPv6 authorities with a port.
func TestServerIPv6Host(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"main": {
				Host:     "[::1]:9092",
				Protocol: "kafka",
			},
		},
	})

	if _, err := document.JSON(); err != nil {
		t.Fatal(err)
	}
}

// TestServerOptionalMembersAreOmittedWhenEmpty checks that unset descriptive
// members do not appear, and set ones do.
func TestServerOptionalMembersAreOmittedWhenEmpty(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"bare": {
				Host:     "broker.example:9092",
				Protocol: "kafka",
			},
			"full": {
				Host:            "broker.example:9093",
				Protocol:        "kafka",
				ProtocolVersion: "3.0",
				Pathname:        "/events",
				Description:     "Primary",
			},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	for _, fragment := range []string{`"protocolVersion":"3.0"`, `"pathname":"/events"`, `"description":"Primary"`} {
		if bytes.Count(data, []byte(fragment)) != 1 {
			t.Fatalf("%s must appear exactly once: %s", fragment, data)
		}
	}
}

// TestSecurityReferencesUseAsyncAPIShape verifies OR reference arrays rather
// than OpenAPI requirement maps, including forward declarations.
func TestSecurityReferencesUseAsyncAPIShape(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Servers: {
			"main": {
				Host:     "broker.example:9092",
				Protocol: "kafka",
				Security: {
					"login",
				},
			},
		},
		SecuritySchemes: {
			"login": asyncapi.RawObject(`{"type":"userPassword"}`),
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte(`"security":[{"$ref":"#/components/securitySchemes/login"}]`)) {
		t.Fatalf("incorrect security shape: %s", data)
	}
}

// TestUnknownSecurityType rejects misspelled AsyncAPI security type names.
func TestUnknownSecurityType(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		SecuritySchemes: {
			"login": asyncapi.RawObject(`{"type":"unknown"}`),
		},
	})

	if _, err := document.JSON(); err == nil {
		t.Fatal("unknown security type accepted")
	}
}

// TestAnnotationLikeServerIDsRejectMissingSecurity ensures server IDs cannot
// hide their authentication requirements from graph validation.
func TestAnnotationLikeServerIDsRejectMissingSecurity(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			Servers: {
				id: {
					Host:     "broker.example:9092",
					Protocol: "kafka",
					Security: {
						id,
					},
				},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/components/securitySchemes/"+id) {
			t.Fatalf("server %q: expected missing security scheme, got %v", id, err)
		}
	}
}

// TestAnnotationLikeSecurityAliasesRejectMissingTargets preserves local scheme
// alias resolution without inspecting opaque raw binding or schema contents.
func TestAnnotationLikeSecurityAliasesRejectMissingTargets(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"example", "default", "schema", "x-send"} {
		document := asyncapi.New("Events", "1", {
			SecuritySchemes: {
				id: asyncapi.RawObject(`{"$ref":"#/components/securitySchemes/missing"}`),
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), "#/components/securitySchemes/missing") {
			t.Fatalf("security scheme %q: expected missing target, got %v", id, err)
		}
	}
}
