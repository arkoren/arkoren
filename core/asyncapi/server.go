package asyncapi

import "fmt"

// Server describes a broker endpoint, not a live broker connection. Security
// references and bindings document requirements without enforcing them. It is a
// value of [Options.Servers], keyed by the server ID that channels select.
//
// Example:
//
//	document := asyncapi.New("Events", "1", {
//		Servers: {
//			"main": {
//				Host:            "broker.example:9092",
//				Protocol:        "kafka",
//				ProtocolVersion: "3.0",
//			},
//		},
//	})
type Server struct {
	// Host is a host or host:port, including a bracketed IPv6 address.
	// Credentials, URI schemes, paths and queries are rejected at export, and
	// so is an empty host.
	Host string

	// Protocol names the protocol the broker speaks, such as "kafka" or "mqtt".
	// It is required.
	Protocol string

	// ProtocolVersion is the documented protocol version. It is metadata, not a
	// negotiation setting. Empty, the default, omits it.
	ProtocolVersion string

	// Pathname is the endpoint path, independent of Host. It documents the
	// protocol endpoint and performs no routing or I/O. Empty, the default,
	// omits it.
	Pathname string

	// Description is a human-readable explanation of the endpoint; no connection
	// is made. Empty, the default, omits it.
	Description string

	// Security lists security scheme IDs from [Options.SecuritySchemes] as
	// alternatives (OR). Server and operation requirements apply independently
	// (AND across these two levels). Referenced IDs may be declared anywhere in
	// the document; duplicates and unresolved IDs are export errors.
	Security []string

	// Bindings holds protocol-specific server binding objects by protocol name.
	// Each must be a JSON object; protocol-specific behavior stays the caller's
	// responsibility.
	Bindings map[string]RawObject
}

// server captures one server declaration under id.
func (root *draft) server(id string, server Server) {
	child := draft{
		object: map[string]any{
			"host":     server.Host,
			"protocol": server.Protocol,
			"bindings": map[string]any{},
		},
	}

	child.text("protocolVersion", server.ProtocolVersion)
	child.text("pathname", server.Pathname)
	child.text("description", server.Description)
	child.references("security", "#/components/securitySchemes/", server.Security)
	child.bindings(server.Bindings)

	root.insert("servers", id, child)
}

// securityScheme captures a raw AsyncAPI security scheme under id.
func (root *draft) securityScheme(id string, object RawObject) {
	value, err := captureObject(object)
	root.fail(err)

	components := draft{
		object: root.object["components"].(map[string]any),
	}
	components.fail(validateID(id))

	items := components.object["securitySchemes"].(map[string]any)

	if _, exists := items[id]; exists {
		components.fail(fmt.Errorf("duplicate security scheme id %q", id))
	} else {
		items[id] = value
	}

	root.fail(components.err)
}
