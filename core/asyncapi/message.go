package asyncapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Message documents one complete wire message of a [Channel]. Values are
// captured when the document is built, so the literal is not retained.
//
// Describe the actual wire payload, not a logical type hidden inside an
// envelope: either give it as a Payload schema, or let an [Envelope] from
// [JSONTopic] or [JSONJob] build the envelope schema of the core messaging
// transports.
//
// Example:
//
//	invoice := asyncapi.Message{
//		Summary:     "An invoice was issued",
//		Payload:     asyncapi.RawSchema(`{"type":"object"}`),
//		ContentType: "application/cloudevents+json",
//		Examples: {
//			{
//				Name: "issued",
//				Payload: map[string]any{
//					"id": "inv-1",
//				},
//			},
//		},
//	}
type Message struct {
	// Summary is a short explanation of the message. Empty, the default, omits
	// it.
	Summary string

	// Description is the detailed wire-message explanation. It documents
	// semantics without adding or validating runtime fields. Empty, the
	// default, omits it.
	Description string

	// ContentType is the wire media type. The default is application/json.
	ContentType string

	// Payload is the schema of the actual wire payload, captured as draft-07 JSON
	// Schema in an explicit Multi Format Schema Object. Exactly one of Payload
	// and Envelope must be set; a nil Payload without an Envelope reports the
	// same nil-provider error as a nil schema anywhere else.
	Payload Schema

	// Envelope describes the wire payload of a core queue job or broadcast topic
	// instead of Payload; see [JSONTopic] and [JSONJob]. It also publishes the
	// logical payload schema as a component.
	Envelope Envelope

	// Examples lists named complete wire payloads in declaration order, encoded
	// to JSON when the document is built. They are annotations and are not
	// checked against the payload schema; a value that cannot be encoded is an
	// export error.
	Examples []Example

	// Bindings holds protocol-specific message binding objects by protocol name.
	// Each must be a JSON object; protocol-specific behavior stays the caller's
	// responsibility.
	Bindings map[string]RawObject
}

// Example is one named wire payload of a [Message].
//
// Example:
//
//	example := asyncapi.Example{
//		Name: "issued",
//		Payload: map[string]any{
//			"id": "inv-1",
//		},
//	}
type Example struct {
	// Name labels the example in generated documentation.
	Name string

	// Payload is any value encoding/json/v2 can marshal, such as a map, a
	// struct or a [jsontext.Value] that keeps numbers exact.
	Payload any
}

// capture builds the draft of one message. wire is the already captured wire
// schema and logical, when not empty, the ID of the component that annotates the
// message with its logical payload.
func (message Message) capture(wire jsontext.Value, logical string) draft {
	child := draft{
		object: map[string]any{
			"contentType": "application/json",
			"bindings":    map[string]any{},
			"payload": map[string]any{
				"schemaFormat": "application/schema+json;version=draft-07",
				"schema":       wire,
			},
		},
	}

	if message.ContentType != "" {
		child.object["contentType"] = message.ContentType
	}

	child.text("summary", message.Summary)
	child.text("description", message.Description)
	child.examples(message.Examples)
	child.bindings(message.Bindings)

	if logical != "" {
		child.object["x-arkoren-logical-payload"] = "#/components/schemas/" + logical
	}

	return child
}

// examples encodes every example immediately and in order, so the document
// shares nothing with the values the caller passed.
func (draft *draft) examples(examples []Example) {
	if len(examples) == 0 {
		return
	}

	items := make([]any, 0, len(examples))

	for _, example := range examples {
		data, err := json.Marshal(example.Payload, json.Deterministic(true))
		draft.fail(err)

		items = append(items, map[string]any{
			"name": example.Name, "payload": jsontext.Value(data),
		})
	}

	draft.object["examples"] = items
}
