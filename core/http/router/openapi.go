package router

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"

	"arkoren.dev/core/http/router/internal/openapi"
	"arkoren.dev/core/http/router/internal/snapshot"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// OpenAPIOptions configures one exported document: document-level metadata, not
// route behavior. When several literals are passed, each non-zero field of a
// later one replaces the earlier value (see [options.Merge]). Security schemes
// are explicit and never inferred from authentication middleware.
//
// Example:
//
//	data, err := routes.OpenAPI("Users", "1", {
//		Description: "Public API",
//		SecuritySchemes: {
//			"bearer": router.RawSchema(`{"type":"http","scheme":"bearer"}`),
//		},
//	})
//	if err != nil {
//		return err
//	}
//	_ = data
type OpenAPIOptions struct {
	// Description is the optional Info description. It accepts CommonMark
	// without interpreting it and does not alter any operation description.
	// Empty omits it.
	Description string

	// SecuritySchemes declare the named schemes that [Operation.Security] may
	// reference: HTTP, API-key and mutual-TLS objects, as JSON. This bounded API
	// rejects other kinds, such as OAuth flows, rather than partially
	// validating them. No middleware is installed or inferred. An invalid
	// scheme is an export error naming it. Empty declares none.
	SecuritySchemes map[string]RawSchema
}

// newDocument merges the layers and captures the settings at construction, not
// at handler request time. A scheme that cannot be parsed or is unsupported is
// kept as the document's first error and reported by export; schemes are
// checked in name order so that error is stable.
func newDocument(layers []OpenAPIOptions) (document snapshot.Document, err error) {
	settings := options.Merge(layers)
	document = snapshot.Document{Description: settings.Description, Schemes: map[string]any{}}

	for _, name := range slices.Sorted(maps.Keys(settings.SecuritySchemes)) {
		var scheme map[string]any

		failure := json.Unmarshal(settings.SecuritySchemes[name], &scheme)

		if failure == nil {
			failure = openapi.ValidateSecurityScheme(name, scheme)
		}

		if err == nil && failure != nil {
			err = fmt.Errorf("security scheme %q: %w", name, failure)
		}

		document.Schemes[name] = scheme
	}

	return document, err
}

// OpenAPI exports only annotated, nonhidden routes as deterministic OpenAPI
// 3.2.1 JSON. It reads the entire router tree, using final group paths and
// synthesizing required string parameters for otherwise undescribed wildcards.
// Catch-alls are opaque and must be omitted or hidden. Declaration
// errors, duplicate IDs and equivalent path templates return contextual errors.
// Schemas remain inline and references are neither rewritten nor fetched.
// Registration must finish before exporting concurrently.
//
// Example:
//
//	data, err := routes.OpenAPI("Users", "1.0")
//	if err != nil {
//		return err
//	}
//	_ = data
func (router *Router) OpenAPI(title, version string, layers ...OpenAPIOptions) ([]byte, error) {
	document, err := newDocument(layers)

	return router.openAPI(title, version, document, err)
}

// OpenAPIHandler returns an ordinary error-returning handler. The options are
// merged and captured now; document JSON or its error is cached once on the
// first request with sync.OnceValues. Routes added before that request are
// included. Later changes do not invalidate the cache. No route is registered,
// compiled, or frozen by construction; finish registration before serving.
//
// Example:
//
//	routes.Get("/openapi.json", routes.OpenAPIHandler("Users", "1.0"), router.OpenAPIOperation)
func (router *Router) OpenAPIHandler(title, version string, layers ...OpenAPIOptions) Handler {
	document, err := newDocument(layers)
	load := sync.OnceValues(func() ([]byte, error) {
		return router.openAPI(title, version, document, err)
	})

	return func(writer http.ResponseWriter, _ *http.Request) error {
		data, err := load()

		if err != nil {
			return err
		}

		writer.Header().Set("Content-Type", "application/json")

		_, err = writer.Write(data)

		return err
	}
}

// OpenAPIOperation describes the route of [Router.OpenAPIHandler]. It documents
// the cached 200 JSON document, whose content is the OpenAPI description itself
// (kept opaque here), and the 500 problem the handler returns when a metadata
// declaration is invalid. The annotation changes no handler behavior and
// registers no route; the application chooses the path and its access policy.
//
// Example:
//
//	routes.Get("/openapi.json", routes.OpenAPIHandler("Users", "1.0"), router.OpenAPIOperation)
var OpenAPIOperation = Operation{
	Summary: "OpenAPI document",
	Description: "Returns the OpenAPI 3.2 description of this application's annotated routes. " +
		"The document is built once on the first request and cached, so routes added later are not included. " +
		"An invalid operation declaration fails the request with a 500 problem.",
	Responses: {
		http.StatusOK: {
			Schema: RawSchema(`{"type":"object","readOnly":true,"required":["openapi","info","paths"]}`),
		},
	},
	Problems: {
		problem.InternalServerError(),
	},
}

// openAPI renders a completed configuration against the current route tree.
// configuration is the first error found while building document, reported
// before anything is exported.
func (router *Router) openAPI(title, version string, document snapshot.Document, configuration error) ([]byte, error) {
	if configuration != nil {
		return nil, fmt.Errorf("openapi: %w", configuration)
	}

	if title == "" || version == "" {
		return nil, fmt.Errorf("openapi: title and version must not be empty")
	}

	document.Title = title
	document.Version = version

	return openapi.Export(document, router.openAPIRoutes())
}

// openAPIRoutes projects only documentation metadata, never executable handlers
// or the public diagnostic wire records. Published metadata remains read-only;
// the exporter detaches its working copies before inferring any declarations.
func (router *Router) openAPIRoutes() []snapshot.Route {
	records := router.root().routes
	routes := make([]snapshot.Route, 0, len(records))

	for _, record := range records {
		routes = append(routes, snapshot.Route{Method: record.Method, Pattern: record.Pattern, Operation: record.operation})
	}

	return routes
}
