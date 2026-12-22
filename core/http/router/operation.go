package router

import "arkoren.dev/foundation/problem"

// Operation documents one route registration for [Router.OpenAPI]. It is plain
// data: it describes requests and responses, and never changes how a handler
// runs, validates input, maps errors or authenticates. Declare it as a package
// variable beside the handler and pass it as the last argument of every
// registration ([Router.Get], [Router.Methods] and the other registration
// methods).
//
// Every field is optional. The common case, one JSON schema for the success
// response, needs only [Operation.Responses]:
//
//	var showUser = router.Operation{
//		ID:          "showUser",
//		Summary:     "Show a user",
//		Description: "Returns one user by ID.",
//		Tags: {
//			"users",
//		},
//		Parameters: {
//			{
//				Name:   "id",
//				In:     "path",
//				Schema: router.RawSchema(`{"type":"integer","minimum":1}`),
//			},
//		},
//		Responses: {
//			http.StatusOK: {
//				Schema: validate.Infer[User](),
//				Headers: {
//					"X-Request-ID": router.RawSchema(`{"type":"string"}`),
//				},
//			},
//		},
//		Problems: {
//			ErrUserNotFound,
//		},
//		Security: {
//			{
//				Name: "bearer",
//			},
//		},
//	}
//
// # Several operations
//
// A registration accepts any number of operations, which merge like option
// layers: a field that a later operation sets (a non-zero value) replaces the
// same field of an earlier one, and lists and maps are replaced whole, never
// joined. A field cannot be reset to its zero value, so a later operation
// cannot clear Hidden or Deprecated. Join lists explicitly with [slices.Concat]
// when a base operation should be extended.
//
//	var createAdmin = router.Operation{
//		Summary: "Create an administrator",
//		Problems: slices.Concat(createUser.Problems, []problem.Details{
//			ErrNotAdministrator,
//		}),
//	}
//	routes.Post("/admins", create, createUser, createAdmin)
//
// Registering with no operation leaves the route unannotated, so it is absent
// from the exported document. Registering the zero Operation annotates the
// route with nothing but its method and path.
//
// # Ownership
//
// Registration renders every schema and example and keeps only that detached
// result. The variable, its slices and its maps can be edited or reused after
// registration without changing a published route. Schema implementations are
// rendered once, at registration; they are not retained.
//
// # Errors
//
// Declarations that cannot be resolved, such as a nil schema, a duplicate
// parameter, an unsupported parameter location, an invalid media type, a
// response status outside 100 to 599, an undeclared security scheme or a
// scheme with scopes it does not accept, never fail registration or change
// request execution. The first one is reported by [Router.OpenAPI] with the
// route it belongs to. A [Hidden] operation suppresses its errors.
type Operation struct {
	// ID is the optional globally unique operationId. A registration that
	// expands to several methods ([Router.Methods], [Router.Any]) must leave it
	// empty, or export reports the duplicate. Empty omits it.
	ID string

	// Summary is a short human-facing label. Empty omits it.
	Summary string

	// Description is the longer documentation. CommonMark is passed through
	// without interpretation or sanitizing. Empty omits it.
	Description string

	// Tags classify the operation. Order is kept. Empty omits them.
	Tags []string

	// Deprecated marks the operation as deprecated in the document only. The
	// route stays callable and no warning header is added. The default is false.
	Deprecated bool

	// Hidden excludes the route from export, including its declaration errors.
	// It does not hide the route from [Router.Routes] or stop requests. The
	// default is false.
	Hidden bool

	// Parameters describe path, query, header and cookie inputs, in the order
	// listed. Undescribed single-segment wildcards of the final path receive
	// required string parameters. Duplicate names within one location are
	// export errors.
	Parameters []Parameter

	// Body describes the request body. The zero value declares no body.
	Body Body

	// Responses describe the answers by HTTP status, which must be 100 to 599.
	// There are no status ranges and no default response. A response is
	// described even when its literal is empty: it then carries only the
	// standard status text.
	Responses map[int]Response

	// Problems describe the RFC 9457 failures the handler returns, each at the
	// status of the [problem.Details] (a zero status is 500) with the media types
	// the router negotiates: application/problem+json, application/json and
	// text/plain. They never infer failures automatically and do not claim that
	// every error of the route has this shape.
	//
	// A problem adds those representations to its status without replacing
	// anything Responses declares there: an explicit description or media
	// type wins, and a response with no description takes the title of the
	// last problem at its status. Several problems may share a status.
	Problems []problem.Details

	// Security lists alternative requirements: the caller must satisfy any one
	// of them. The named schemes must be declared in
	// [OpenAPIOptions.SecuritySchemes]. Empty means the operation declares no
	// requirement.
	Security []Requirement
}

// Parameter describes one named input of an [Operation].
//
// Example:
//
//	var list = router.Operation{
//		Parameters: {
//			{
//				Name:   "limit",
//				In:     "query",
//				Schema: router.RawSchema(`{"type":"integer","maximum":100}`),
//			},
//		},
//	}
type Parameter struct {
	// Name is the parameter name. Path parameters must appear in the final
	// route pattern, including group prefixes. Header names compare
	// case-insensitively. Required.
	Name string

	// In is the location: "path", "query", "header" or "cookie". Path
	// parameters are always required in the document; the others are optional.
	// There is no setting to require a non-path parameter or choose a
	// serialization style. Required.
	In string

	// Schema describes the value. The declaration neither parses nor validates
	// the incoming value. A nil schema is an export error. Required.
	Schema Schema
}

// Body describes the request body of an [Operation]. The body is required in
// the document unless [Body.Optional] is set; neither setting rejects a request,
// because handlers own parsing and validation.
//
// Example:
//
//	var create = router.Operation{
//		Body: {
//			Schema: validate.Infer[NewUser](),
//			Examples: {
//				"ada": NewUser{Name: "Ada"},
//			},
//		},
//	}
type Body struct {
	// Schema describes the representation at [Body.Media]. A nil schema is an
	// export error, so a body that sets any other field must set it.
	Schema Schema

	// Media is the media type of Schema. Empty selects application/json. It must
	// parse as type/subtype.
	Media string

	// Optional documents that the body may be absent. The default is false, so a
	// body is required.
	Optional bool

	// Examples are named examples of the Schema representation. Each value is
	// encoded as JSON, with sorted map keys, when the route is registered. An
	// encoding failure is an export error. Examples are descriptive and are not
	// validated against the schema.
	Examples map[string]any

	// Alternatives add further representations by media type, for example an
	// XML twin of a JSON body. Repeating Media as a key here is an export error.
	Alternatives map[string]Representation
}

// Response describes one answer of an [Operation]. Declarations do not select
// an encoder, set headers, negotiate content or validate output.
//
// Example:
//
//	var download = router.Operation{
//		Responses: {
//			http.StatusOK: {
//				Description: "The file.",
//				Media:       "application/octet-stream",
//				Schema:      router.RawSchema(`{"type":"string","format":"binary"}`),
//				Headers: {
//					"Content-Disposition": router.RawSchema(`{"type":"string"}`),
//				},
//			},
//			http.StatusNoContent: {},
//		},
//	}
type Response struct {
	// Description is the human-facing meaning of the response. Empty uses the
	// title of a problem declared at the same status, otherwise the standard
	// HTTP status text.
	Description string

	// Schema describes the body at [Response.Media]. Nil declares no body,
	// unless Media, Examples or Alternatives are set: then it is an export
	// error.
	Schema Schema

	// Media is the media type of Schema. Empty selects application/json.
	Media string

	// Examples are named examples of the Schema representation, encoded like
	// [Body.Examples].
	Examples map[string]any

	// Alternatives add further representations by media type, which describe
	// content negotiation. Repeating Media here is an export error.
	Alternatives map[string]Representation

	// Headers describe response headers by name without adding them at run
	// time, for example Location of a redirect. Names must be HTTP tokens and
	// compare case-insensitively; two spellings of one name are an export error.
	Headers map[string]Schema
}

// Representation is one media type of a [Body] or [Response] besides the one
// described by its Schema field.
//
// Example:
//
//	var export = router.Operation{
//		Responses: {
//			http.StatusOK: {
//				Schema: validate.Infer[Report](),
//				Alternatives: {
//					"text/csv": {
//						Schema: router.RawSchema(`{"type":"string"}`),
//					},
//				},
//			},
//		},
//	}
type Representation struct {
	// Schema describes the representation. A nil schema is an export error.
	Schema Schema

	// Examples are named examples of this representation, encoded like
	// [Body.Examples].
	Examples map[string]any
}

// Requirement is one alternative way to satisfy an [Operation]'s security.
//
// Example:
//
//	var upload = router.Operation{
//		Security: {
//			{
//				Name: "bearer",
//			},
//			{
//				Name: "apiKey",
//			},
//		},
//	}
type Requirement struct {
	// Name is a scheme declared in [OpenAPIOptions.SecuritySchemes]. Required.
	Name string

	// Scopes are the required scopes. The supported non-OAuth schemes accept
	// none, so a non-empty list is an export error for them.
	Scopes []string
}
