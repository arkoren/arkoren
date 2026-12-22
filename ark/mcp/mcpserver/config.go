package mcpserver

import (
	"log/slog"

	"arkoren.dev/core/mcp"
	"arkoren.dev/core/service/telemetry"
)

// Options configures [New]. Every field is optional. When [New] receives several
// literals, each non-zero field of a later one replaces the earlier value as a
// whole (see [options.Merge]): a later Tools list replaces the earlier list
// instead of extending it, so join lists from several sources with
// [slices.Concat] before passing them. A field cannot be reset to its zero value
// by a later literal. The published [Server] keeps its own copy of the tool
// list; loggers, telemetry services and handler captures stay shared.
//
// Example:
//
//	server, err := mcpserver.New("catalog", "1.0", {
//		Tools: {
//			status,
//		},
//		Logger: slog.Default(),
//	})
//	if err != nil {
//		return err
//	}
//	routes := router.New()
//	routes.Group("/mcp", server.Register)
type Options struct {
	// Tools is the complete list of managed definitions, in registration order.
	// [New] rejects invalid definitions and duplicate names before registering
	// anything with the SDK. The default is no managed tool, which leaves only
	// native additions made through [Server.Server]. A tool without an
	// availability policy is offered to every caller.
	Tools []mcp.Tool

	// Logger receives the original local failures of tools and availability
	// policies, which can contain application secrets, so protect its storage.
	// The default is [slog.Default], resolved at construction.
	Logger *slog.Logger

	// Telemetry is the shared telemetry service recording tool calls. Arguments,
	// outputs and error messages are never recorded. The default follows
	// [telemetry.Default] on every call.
	Telemetry *telemetry.Telemetry
}
