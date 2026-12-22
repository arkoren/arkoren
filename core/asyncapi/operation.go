package asyncapi

// Operation documents what this application sends or receives on one channel.
// It is a value of [Options.Send] or [Options.Receive], keyed by the operation
// ID. The annotation dispatches no message and registers no handler.
//
// Example:
//
//	document := asyncapi.New("Events", "1", {
//		Send: {
//			"publish-invoice": {
//				Summary: "Publish invoices",
//				Channel: "invoices",
//				Messages: {
//					"issued",
//				},
//			},
//		},
//	})
type Operation struct {
	// Summary is a short explanation. Empty, the default, omits it.
	Summary string

	// Description is a detailed explanation. Empty, the default, omits it.
	Description string

	// Channel is the ID of the channel the operation uses, from
	// [Options.Channels]. The channel may be declared anywhere in the document;
	// an unresolved ID is an export error. It is required.
	Channel string

	// Messages lists the IDs of the channel messages the operation handles,
	// in declaration order. Selection is required, so an operation never means
	// "every message" implicitly, and duplicates are errors. References always
	// point to channel messages, never to an independent message collection.
	Messages []string

	// Security lists security scheme IDs from [Options.SecuritySchemes] as
	// alternatives (OR). They apply in addition to server-level requirements,
	// not in place of them. Duplicates and unresolved IDs are export errors.
	Security []string

	// Bindings holds protocol-specific operation binding objects by protocol
	// name, independent of server, channel and message bindings.
	Bindings map[string]RawObject
}

// operation captures one operation declaration under id. Direction is the
// AsyncAPI action value ("send" or "receive"), taken from the map the entry came
// from; it is a wire value, not a behavior flag.
func (root *draft) operation(id, direction string, operation Operation) {
	child := draft{
		object: map[string]any{
			"action":   direction,
			"channel":  map[string]any{"$ref": "#/channels/" + operation.Channel},
			"bindings": map[string]any{},
		},
	}
	child.fail(validateID(operation.Channel))

	child.references("messages", "#/channels/"+operation.Channel+"/messages/", operation.Messages)
	child.text("summary", operation.Summary)
	child.text("description", operation.Description)
	child.references("security", "#/components/securitySchemes/", operation.Security)
	child.bindings(operation.Bindings)

	root.insert("operations", id, child)
}
