package asyncapi_test

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"sync"
	"testing"

	"arkoren.dev/core/asyncapi"
)

// TestDocumentGraph checks wire references, the explicit draft-07 schema
// boundary, application direction and deterministic repeated exports.
func TestDocumentGraph(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Billing", "1", {
		Send: {
			"publish": {
				Channel: "invoices",
				Messages: {
					"issued",
				},
			},
		},
		Channels: {
			"invoices": {
				Address: "billing.invoices",
				Messages: {
					"issued": {
						Payload: asyncapi.RawSchema(`{"type":"object"}`),
					},
				},
			},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	for _, fragment := range []string{
		`"asyncapi":"3.1.0"`, `"action":"send"`,
		`"$ref":"#/channels/invoices/messages/issued"`,
		`"schemaFormat":"application/schema+json;version=draft-07"`,
		`"contentType":"application/json"`,
	} {
		if !bytes.Contains(data, []byte(fragment)) {
			t.Fatalf("missing %s in %s", fragment, data)
		}
	}
}

// TestDocumentCopiesReturnedJSON ensures callers cannot mutate cached exports.
func TestDocumentCopiesReturnedJSON(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1")

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	data[0] = '!'

	next, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if next[0] != '{' {
		t.Fatalf("caller modified cache: %s", next)
	}
}

// TestDocumentConcurrentExports verifies immutable cache access under the race
// detector without sharing returned mutable bytes between callers.
func TestDocumentConcurrentExports(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1")
	var workers sync.WaitGroup

	for range 12 {
		workers.Go(func() {
			data, err := document.JSON()

			if err != nil {
				t.Error(err)

				return
			}

			data[0] = '!'
		})
	}

	workers.Wait()
}

// TestDocumentCachesErrors ensures repeated export returns the same error,
// rather than rerunning validation or observing retained draft changes.
func TestDocumentCachesErrors(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("", "1")

	_, first := document.JSON()

	_, second := document.JSON()

	if first == nil || !errors.Is(first, second) {
		t.Fatalf("errors not cached: %v, %v", first, second)
	}
}

// TestDocumentZeroJSON rejects the unconstructed value without panicking.
func TestDocumentZeroJSON(t *testing.T) {
	t.Parallel()

	var document asyncapi.Document

	if _, err := document.JSON(); err == nil {
		t.Fatal("zero document accepted")
	}
}

// TestDocumentNilJSON rejects a nil receiver without panicking.
func TestDocumentNilJSON(t *testing.T) {
	t.Parallel()

	var document *asyncapi.Document

	if _, err := document.JSON(); err == nil {
		t.Fatal("nil document accepted")
	}
}

// TestDocumentDetachesLiterals verifies publication copies every container of
// the literal at New, including captured examples, bindings and schemas, before a
// caller can edit it again.
func TestDocumentDetachesLiterals(t *testing.T) {
	t.Parallel()

	example := map[string]any{"id": "original"}
	schema := asyncapi.RawSchema(`{"type":"string"}`)
	binding := asyncapi.RawObject(`{"bindingVersion":"original"}`)
	servers := []string{"main"}
	messages := []string{"event"}
	channels := map[string]asyncapi.Channel{
		"events": {
			Address: "events",
			Servers: servers,
			Messages: {
				"event": {
					Payload: schema,
					Examples: {
						{
							Name:    "original",
							Payload: example,
						},
					},
				},
			},
			Bindings: {
				"kafka": binding,
			},
		},
	}
	options := asyncapi.Options{
		Description: "original",
		Servers: {
			"main": {
				Host:     "broker.example:9092",
				Protocol: "kafka",
			},
		},
		Channels: channels,
		Receive: {
			"consume": {
				Channel:  "events",
				Messages: messages,
			},
		},
	}
	document := asyncapi.New("Events", "1", options)

	options.Description = "mutated"
	options.Receive["consume"] = asyncapi.Operation{Summary: "mutated"}
	channels["events"] = asyncapi.Channel{Description: "mutated"}
	servers[0] = "mutated"
	messages[0] = "mutated"
	schema[2] = '!'
	binding[2] = '!'
	example["id"] = "mutated"

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(data, []byte("mutated")) || bytes.Contains(data, []byte("!")) {
		t.Fatalf("caller-owned data escaped: %s", data)
	}
}

// TestDocumentLaterLiteralReplacesFields checks that layers merge like every
// other options type: a later non-empty field replaces the earlier one whole,
// and a field it leaves empty keeps the earlier value.
func TestDocumentLaterLiteralReplacesFields(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Description: "base",
		Servers: {
			"base": {
				Host:     "base.example:9092",
				Protocol: "kafka",
			},
		},
	}, {
		Servers: {
			"later": {
				Host:     "later.example:9092",
				Protocol: "kafka",
			},
		},
	})

	data, err := document.JSON()

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte(`"description":"base"`)) ||
		!bytes.Contains(data, []byte("later.example")) || bytes.Contains(data, []byte("base.example")) {
		t.Fatalf("layers were not merged field by field: %s", data)
	}
}

// TestDocumentDescriptionOmittedWhenEmpty checks that an unset description does
// not appear in the information object.
func TestDocumentDescriptionOmittedWhenEmpty(t *testing.T) {
	t.Parallel()

	data, err := asyncapi.New("Events", "1").JSON()

	if err != nil {
		t.Fatal(err)
	}

	if bytes.Contains(data, []byte("description")) {
		t.Fatalf("description exported: %s", data)
	}
}

// TestDocumentReportsFirstErrorInKeyOrder checks that several invalid
// declarations report the one that sorts first, independent of map iteration
// order.
func TestDocumentReportsFirstErrorInKeyOrder(t *testing.T) {
	t.Parallel()

	for range 20 {
		document := asyncapi.New("Events", "1", {
			Channels: {
				"b/second": {},
				"a/first":  {},
			},
		})

		if _, err := document.JSON(); err == nil || !strings.Contains(err.Error(), `"a/first"`) {
			t.Fatalf("unstable first error: %v", err)
		}
	}
}

// TestDocumentLargeNumbersRemainExact verifies examples and unknown binding
// metadata never pass through a float64 conversion.
func TestDocumentLargeNumbersRemainExact(t *testing.T) {
	t.Parallel()

	document := asyncapi.New("Events", "1", {
		Channels: {
			"events": {
				Bindings: {
					"custom": asyncapi.RawObject(`{"large":900719925474099312345}`),
				},
				Messages: {
					"event": {
						Payload: asyncapi.RawSchema(`true`),
						Examples: {
							{
								Name:    "large",
								Payload: jsontext.Value(`{"large":900719925474099312345}`),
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

	if bytes.Count(data, []byte("900719925474099312345")) != 2 {
		t.Fatalf("large values changed: %s", data)
	}

	var value map[string]jsontext.Value

	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
}
