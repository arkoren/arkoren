package asyncapi

import (
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"slices"
)

// Channel declares one address and its wire messages. It is a value of
// [Options.Channels], keyed by the channel ID that operations refer to.
//
// Example:
//
//	document := asyncapi.New("Events", "1", {
//		Channels: {
//			"invoices": {
//				Address:     "billing.invoices",
//				Description: "Invoice lifecycle",
//				Messages: {
//					"issued": {
//						Payload: asyncapi.RawSchema(`{"type":"object"}`),
//					},
//				},
//			},
//		},
//	})
type Channel struct {
	// Address is the literal broker address, independent of the channel ID. The
	// default, empty, means an unknown address and exports as null; address
	// templates are unsupported.
	Address string

	// Description is a human-readable explanation. Empty, the default, omits it.
	Description string

	// Servers lists the IDs of the servers from [Options.Servers] the channel is
	// available on. Every channel must select at least one server when the
	// document declares any servers; with none declared a portable channel may
	// omit it. Duplicates and unresolved IDs are export errors.
	Servers []string

	// Messages declares the wire messages by ID. Operations select from these
	// IDs.
	Messages map[string]Message

	// Bindings holds protocol-specific channel binding objects by protocol name.
	// Each must be a JSON object; protocol-specific behavior stays the caller's
	// responsibility.
	Bindings map[string]RawObject
}

// channelDraft is the draft of one channel together with the state its typed
// envelope messages share.
type channelDraft struct {
	// draft owns channel metadata and detached message registrations.
	draft

	// id namespaces logical payload component IDs across channels.
	id string

	// schemas holds captured logical schemas to publish into root components.
	schemas map[string]jsontext.Value

	// identities detects typed envelope discriminator collisions on this channel.
	identities map[string]bool
}

// channel captures one channel declaration under id, together with the logical
// payload schemas of its typed envelope messages.
func (root *draft) channel(id string, channel Channel) {
	child := &channelDraft{
		draft: draft{
			object: map[string]any{
				"address":  nil,
				"messages": map[string]any{},
				"bindings": map[string]any{},
			},
		},
		id:         id,
		schemas:    map[string]jsontext.Value{},
		identities: map[string]bool{},
	}

	if channel.Address != "" {
		child.object["address"] = channel.Address
	}

	child.text("description", channel.Description)
	child.references("servers", "#/servers/", channel.Servers)
	child.bindings(channel.Bindings)

	for _, messageID := range slices.Sorted(maps.Keys(channel.Messages)) {
		child.message(messageID, channel.Messages[messageID])
	}

	root.insert("channels", id, child.draft)
	root.logicalSchemas(child.schemas)
}

// message captures one message of the channel. A typed envelope supplies the
// wire schema and publishes its logical payload as a component named
// <channel>.<message>; anything else supplies the wire schema as Payload.
func (channel *channelDraft) message(id string, message Message) {
	var wire jsontext.Value
	var logical string

	switch {
	case message.Envelope.kind == envelopeNone:
		var err error

		wire, err = captureSchema(message.Payload)
		channel.fail(err)
	case message.Payload != nil:
		channel.fail(fmt.Errorf("message %q: Payload and Envelope are mutually exclusive", id))
	default:
		logical = channel.id + "." + id
		wire = message.Envelope.wire
		channel.fail(message.Envelope.err)
		channel.claim(message.Envelope)
		channel.schemas[logical] = slices.Clone(message.Envelope.logical)
	}

	channel.insert("messages", id, message.capture(wire, logical))
}

// claim reserves a typed envelope's discriminator identity on this channel. Raw
// Payload messages cannot prove overlap, so only envelopes are tracked: an
// identity may not repeat, and a topic and a job may not share a name because
// their wire schemas overlap, which a queue discriminator cannot resolve. Jobs
// with the same name on different queues stay disjoint.
func (channel *channelDraft) claim(envelope Envelope) {
	identity := "broadcast:" + envelope.name
	opposite := "queue-name:" + envelope.name

	if envelope.kind == envelopeJob {
		identity = "queue:" + envelope.queue + ":" + envelope.name
		opposite = "broadcast:" + envelope.name
		channel.identities["queue-name:"+envelope.name] = true
	}

	if channel.identities[opposite] {
		channel.fail(fmt.Errorf("overlapping wire discriminator name %q between topic and job", envelope.name))
	}

	if channel.identities[identity] {
		channel.fail(fmt.Errorf("duplicate wire discriminator identity %q", identity))
	}

	channel.identities[identity] = true
}

// logicalSchemas publishes detached logical payload schemas captured by typed
// channel messages. Duplicate component IDs, including dotted-name collisions,
// fail rather than silently replacing the first declaration.
func (root *draft) logicalSchemas(schemas map[string]jsontext.Value) {
	components := root.object["components"].(map[string]any)
	items := components["schemas"].(map[string]any)

	for _, id := range slices.Sorted(maps.Keys(schemas)) {
		if _, exists := items[id]; exists {
			root.fail(fmt.Errorf("duplicate logical schema id %q", id))

			continue
		}

		items[id] = slices.Clone(schemas[id])
	}
}
