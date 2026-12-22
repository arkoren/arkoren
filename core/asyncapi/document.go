package asyncapi

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"sync"

	"arkoren.dev/core/asyncapi/internal/graph"
	"arkoren.dev/core/options"
)

// Document is an immutable asynchronous API description. Its zero value is
// invalid; use [New]. Export results, including errors, are cached concurrently.
//
// Example:
//
//	document := asyncapi.New("Events", "1")
//	data, err := document.JSON()
//	if err != nil {
//		log.Fatal(err)
//	}
//	_ = data
type Document struct {
	// load owns the immutable encoded document and its once-only validation.
	load func() ([]byte, error)
}

// Options describes the graph of a [Document]: its servers, channels with their
// messages, and the operations this application performs on them. Every field
// is optional. The nested literals mirror the OpenAPI ones where the idea is the
// same: a map key is the identity of the entry it names, so an entry can never
// be declared twice, and lists keep their declaration order.
//
// When [New] receives several literals, each non-empty field of a later one
// replaces the earlier value as a whole; maps are never joined, so a base
// document is extended by copying its maps (maps.Clone, maps.Copy) before
// adding entries. Entries are captured in sorted key order, which makes the
// first reported error depend on the declarations alone. Identities are
// letters, digits, dots, underscores and hyphens. Channels, servers, messages
// and security schemes may refer to each other regardless of declaration order;
// references are checked when the document is exported.
//
// Example:
//
//	document := asyncapi.New("Billing", "1.0", {
//		Description: "Billing event contracts",
//		Channels: {
//			"invoices": {
//				Address: "billing.invoices",
//				Messages: {
//					"issued": {
//						Payload: asyncapi.RawSchema(`{"type":"object"}`),
//					},
//				},
//			},
//		},
//		Send: {
//			"publish-invoice": {
//				Channel: "invoices",
//				Messages: {
//					"issued",
//				},
//			},
//		},
//	})
//	data, err := document.JSON()
type Options struct {
	// Description is the human-readable description of the whole document. It
	// documents the contract and affects no messaging. Empty, the default,
	// omits it.
	Description string

	// Servers declares the broker endpoints by ID. Omitted by default; when any
	// server is declared, every channel must select at least one of them.
	Servers map[string]Server

	// SecuritySchemes declares raw AsyncAPI security schemes by ID. JSON syntax,
	// supported type names and local references are checked; this is not a full
	// protocol validator and configures no authentication.
	SecuritySchemes map[string]RawObject

	// Channels declares the addresses and wire messages by ID.
	Channels map[string]Channel

	// Send declares, by operation ID, what this application sends. Operation IDs
	// are shared with Receive: the same ID in both maps is an export error.
	Send map[string]Operation

	// Receive declares, by operation ID, what this application receives. It
	// describes the application's perspective, not the broker's.
	Receive map[string]Operation
}

// New captures an AsyncAPI 3.1 description without I/O. The optional literals
// are merged in order (see [Options]) and captured immediately, so neither they
// nor the maps and slices inside them are retained: changing a literal after
// New cannot change the document. Required title and version, graph errors and
// every invalid declaration are reported by [Document.JSON] and
// [Document.Handler], never by New, and are cached like a successful export.
//
// Example:
//
//	document := asyncapi.New("Billing", "1.0", {
//		Description: "Billing event contracts",
//	})
//	_ = document.Handler()
func New(title, version string, layers ...Options) *Document {
	settings := options.Merge(layers)

	root := draft{
		object: map[string]any{
			"asyncapi":   "3.1.0",
			"info":       map[string]any{"title": title, "version": version},
			"channels":   map[string]any{},
			"operations": map[string]any{},
			"servers":    map[string]any{},
			"components": map[string]any{
				"securitySchemes": map[string]any{},
				"schemas":         map[string]any{},
			},
		},
	}

	if settings.Description != "" {
		root.object["info"].(map[string]any)["description"] = settings.Description
	}

	for _, id := range slices.Sorted(maps.Keys(settings.Servers)) {
		root.server(id, settings.Servers[id])
	}

	for _, id := range slices.Sorted(maps.Keys(settings.SecuritySchemes)) {
		root.securityScheme(id, settings.SecuritySchemes[id])
	}

	for _, id := range slices.Sorted(maps.Keys(settings.Channels)) {
		root.channel(id, settings.Channels[id])
	}

	for _, id := range slices.Sorted(maps.Keys(settings.Send)) {
		root.operation(id, "send", settings.Send[id])
	}

	for _, id := range slices.Sorted(maps.Keys(settings.Receive)) {
		root.operation(id, "receive", settings.Receive[id])
	}

	data, err := json.Marshal(root.object, json.Deterministic(true))
	root.fail(err)

	err = root.err

	return &Document{
		load: sync.OnceValues(func() ([]byte, error) {
			if err != nil {
				return nil, fmt.Errorf("asyncapi: %w", err)
			}

			if err := graph.Validate(data); err != nil {
				return nil, fmt.Errorf("asyncapi: %w", err)
			}

			return data, nil
		}),
	}
}

// JSON returns a detached copy of the deterministic document bytes. Both
// successful validation and failures are cached once. Nil and zero Documents
// return an error. Mutating the returned bytes never affects future exports.
//
// Example:
//
//	data, err := asyncapi.New("Events", "1").JSON()
//	if err != nil {
//		log.Fatal(err)
//	}
//	_ = data
func (document *Document) JSON() ([]byte, error) {
	if document == nil || document.load == nil {
		return nil, fmt.Errorf("asyncapi: document must be constructed with New")
	}

	data, err := document.load()

	return bytes.Clone(data), err
}
