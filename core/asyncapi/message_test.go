package asyncapi_test

import (
	"bytes"
	"testing"

	"arkoren.dev/core/asyncapi"
)

// TestWireExampleReferenceIsLiteral ensures dollar-ref keys inside payloads
// are not mistaken for document graph references.
func TestWireExampleReferenceIsLiteral(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
				Messages: {
					"event": {
						Payload: asyncapi.RawSchema(`true`),
						Examples: {
							{
								Name: "literal",
								Payload: map[string]string{
									"$ref": "#/not-a-document-pointer",
								},
							},
						},
					},
				},
			},
		},
	})

	if _, err := document.JSON(); err != nil {
		t.Fatal(err)
	}
}

// TestMessageExamplesKeepDeclarationOrder checks that examples stay an ordered
// list, because the exported array order is part of the document.
func TestMessageExamplesKeepDeclarationOrder(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
				Messages: {
					"event": {
						Payload: asyncapi.RawSchema(`true`),
						Examples: {
							{
								Name:    "b",
								Payload: 2,
							},
							{
								Name:    "a",
								Payload: 1,
							},
						},
					},
				},
			},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte(`"examples":[{"name":"b","payload":2},{"name":"a","payload":1}]`)) {
		t.Fatalf("examples reordered: %s", data)
	}
}

// TestMessageDefaultsAndOverridesContentType checks the JSON default and an
// explicit media type.
func TestMessageDefaultsAndOverridesContentType(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Address: "events",
				Messages: {
					"plain": {
						Payload: asyncapi.RawSchema(`true`),
					},
					"cloud": {
						Payload:     asyncapi.RawSchema(`true`),
						ContentType: "application/cloudevents+json",
					},
				},
			},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if bytes.Count(data, []byte(`"contentType":"application/json"`)) != 1 ||
		bytes.Count(data, []byte(`"contentType":"application/cloudevents+json"`)) != 1 {
		t.Fatalf("content types: %s", data)
	}
}
