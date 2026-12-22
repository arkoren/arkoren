---
title: Describing Operations
description: Align typed requests and responses with explicit parameters, errors, examples, and security declarations.
order: 20
summary:
  - Reuse a typed request schema while keeping runtime decoding and validation explicit.
  - Declare parameters, response media and headers, input problems, and request examples.
  - Describe authentication requirements without confusing declarations with enforcement.
  - Recognize schema export limits and catch invalid declarations before deployment.
---

# Describing Operations

A client needs to know what to send and how to interpret both success and failure.
A `router.Operation` literal records that contract beside your handler
registration. Declare it as a package variable next to the handler and pass it
as the last argument of the registration. Reuse the handler's input schema and
output type where possible, but keep decoding, validation, and response writing
explicit: declarations do not bind or execute those steps for you.

These examples assume an existing `routes` router and the `Greeting` output type
from the [overview](overview.md). They use `net/http`,
`arkoren.dev/core/http/request`, `arkoren.dev/core/http/response`,
`arkoren.dev/core/http/router`, and `arkoren.dev/foundation/validate`.

## Describe Input

To let a caller choose the greeting's name, define a narrow request type and its
[validation schema](../validation/structs-and-reuse.md):

```go
type GreetingInput struct {
	Name string `json:"name"`
}

var greetingInput = validate.Struct[GreetingInput]({
	"Name": validate.String().Required(),
})
```

The handler must actually decode and validate that input before producing its
typed response:

```go
func createGreeting(writer http.ResponseWriter, incoming *http.Request) error {
	input, err := request.ParseJSON(incoming, greetingInput)
	if err != nil {
		return err
	}

	return response.JSON(writer, http.StatusOK, Greeting{Message: "Hello, " + input.Name})
}
```

`ParseJSON` returns the parsed, validated input, with schema defaults applied.
An invalid request returns an error instead of reaching the success response.
Now reuse the schema in the operation description. The body is documented as
`application/json` and as required unless you set `Optional`, and `Responses`
is keyed by status:

```go
createGreetingOperation := router.Operation{
	ID: "createGreeting",
	Body: {
		Schema: greetingInput,
	},
	Responses: {
		http.StatusOK: {
			Schema: validate.Infer[Greeting](),
		},
	},
}

routes.Post("/greeting", createGreeting, createGreetingOperation)
```

Set `Body.Media` for another media type, and `Body.Optional` when the body may be
absent. That flag is separate from a schema's required properties, and neither
declaration rejects requests by itself. A body that sets any field must set its
`Schema`.

A registration accepts any number of operations. A later one replaces the
non-zero fields of an earlier one, and lists and maps are replaced whole, so
declare shared parts once and join lists with `slices.Concat` when a route adds
to them.

## Describe Failures

The success declaration does not discover the errors returned by `ParseJSON`.
Add its known input problems as `Problems` of an operation passed after the
first:

```go
inputProblems := router.Operation{
	Problems: {
		request.ErrInvalidJSON,
		request.ErrValidationFailed,
		request.ErrBodyTooLarge,
	},
}

routes.Post("/greeting", createGreeting, createGreetingOperation, inputProblems)
```

These describe malformed JSON at `400`, decoding or validation violations at
`422`, and an oversized body at `413`. Operational failures can also escape
parsing; this list is not a claim that every failure has one of those identities.
See [request validation](../http-fundamentals/requests.md#validate-input) for the
runtime boundary.

`Problems` takes `problem.Details` and describes the router's negotiated RFC 9457
wire response at its status: `application/problem+json`, `application/json`, and
`text/plain`. A zero status becomes `500`. The schema does not expose the Go
value's private fields or error cause. Declare application and middleware problems
explicitly, matching your actual [error mapping](../http-fundamentals/error-handling.md).

## Add Parameters

For a route such as `/greetings/{id}`, describe an identifier and optional inputs
independently of the body, in `Parameters`:

```go
lookup := router.Operation{
	Parameters: {
		{
			Name:   "id",
			In:     "path",
			Schema: router.RawSchema(`{"type":"integer","minimum":1}`),
		},
		{
			Name:   "language",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string"}`),
		},
		{
			Name:   "X-Request-ID",
			In:     "header",
			Schema: router.RawSchema(`{"type":"string"}`),
		},
	},
}
```

The supported locations are `path`, `query`, `header`, and `cookie`. Path parameters
are always required; all other parameters are optional in the document. There is
no setting to require a non-path parameter or choose its serialization style.
Schema constraints do not change these limits or parse the incoming value.

Export checks path parameter names against the final path, including group
prefixes. Undescribed single-segment wildcards receive required string parameters;
an explicit declaration supplies the schema instead. Duplicate names within one
location fail export, with case-insensitive comparison for header parameters.

## Describe Responses

Choose declarations that match what the handler writes. A response with a
`Schema` describes a body; one without describes a status alone. For a redirect,
declare its status and destination header:

```go
redirect := router.Operation{
	Responses: {
		http.StatusSeeOther: {
			Description: "Continue at the returned location",
			Headers: {
				"Location": router.RawSchema(`{"type":"string","format":"uri-reference"}`),
			},
		},
	},
}
```

Statuses must be integers from `100` through `599`; there are no status-range or
`default` response declarations. An empty description uses standard HTTP status
text, and a response whose literal is empty is still described.

For a binary download, describe the media type rather than inventing a JSON body:

```go
download := router.Operation{
	Responses: {
		http.StatusOK: {
			Media:  "application/octet-stream",
			Schema: router.RawSchema(`{"type":"string","format":"binary"}`),
			Headers: {
				"Content-Disposition": router.RawSchema(`{"type":"string"}`),
			},
		},
	},
}
```

List further representations of one status in `Alternatives`, keyed by media
type; repeating the main `Media` there is an export error. Request and response
media types must parse as a type/subtype. These declarations do not select an encoder,
set headers, negotiate content, or validate output. Check the actual behavior of
[downloads and other integrations](built-in-handlers.md#manual-contracts), including
[streaming responses](../http-fundamentals/streaming-responses.md).

Response header names match case-insensitively within one status, so declaring
`x-request-id` and `X-Request-ID` together fails export, as do invalid header
names.

## Request Examples

To show clients a valid greeting request, add a named example to the body:

```go
withExample := router.Operation{
	Body: {
		Schema: greetingInput,
		Examples: {
			"personalGreeting": GreetingInput{Name: "Ada"},
		},
	},
}
```

The example is for the request body, not a response; `Responses` take
`Examples` too. Its JSON encoding is captured at registration, but it is not
validated against the schema. Encoding failures become export errors.

## Declare Security

If your routes enforce bearer authentication, name that scheme in the export
options:

```go
document, err := routes.OpenAPI("Greeting API", "1.0.0", {
	SecuritySchemes: {
		"bearer": router.RawSchema(`{"type":"http","scheme":"bearer"}`),
	},
})
```

Then reference it in each protected route's operation:

```go
protected := router.Operation{
	Security: {
		{
			Name: "bearer",
		},
	},
}
```

This declares a requirement; it does not install authentication or authorization.
Configure the [actual authentication policy](../authentication/overview.md)
separately and declare its relevant error responses. Middleware does not supply
schemes or requirements automatically. Pass the same options to
`OpenAPIHandler` if you also serve the JSON.

The supported schemes are HTTP, API-key, and mutual TLS. HTTP requires a valid
`scheme` token. API-key requires a nonempty `name` and an `in` location of `query`,
`header`, or `cookie`; a header name must be an HTTP token. For example:

```json
{
  "type": "apiKey",
  "name": "X-API-Key",
  "in": "header"
}
```

OAuth flows and OpenID Connect scheme definitions are unsupported. Scheme names
use letters, digits, `.`, `_`, or `-`; unsupported fields are rejected except
`x-` extensions. Standard supported fields must be strings.

Every referenced scheme must be declared. The entries of `Security` describe
alternatives (OR), not a combined requirement (AND). Nonempty scopes fail export.
The document API has no server URL setting.

## Schema Limits

Bodies, responses, parameters, and headers accept `router.Schema`, an interface
with `JSONSchema() ([]byte, error)`. Published validation schemas implement it,
but export includes only their representable rules. Cross-field comparisons,
conditions, custom checks, normalizers, and clock-based rules remain runtime
behavior; see [JSON Schema](../validation/json-schema.md).

`validate.Infer[T]()` describes a Go type's JSON output without applying value
rules. Interfaces and opaque custom `MarshalJSON` implementations produce open
schemas unless a supported explicit type provider describes their shape.
Recursive types become open at the repeated level, and pointer nil values are
not modeled. Types without a JSON representation produce inference errors.

If inference cannot describe your wire shape, supply `router.RawSchema`. Its root
must be a JSON object or boolean, not an array, string, or null. The router checks
syntax and root shape, not arbitrary JSON Schema keywords. Schema bytes are
captured at declaration time and remain inline; references are neither rewritten
nor fetched. Successful export is not proof of equivalence with your runtime
validator or encoder.

## Check Declarations

Use `Summary`, `Description`, and `Tags` to identify and organize operations.
Descriptions pass CommonMark through without interpretation or sanitization.
`Deprecated: true` labels an operation but does not disable it or add a warning
header.

Nonempty operation IDs must be unique across the whole document. If one
registration expands to several methods, omit its ID or register each method
separately with a unique ID. Equivalent templates such as `/users/{id}` and
`/users/{name}` also conflict, even under different methods. `QUERY` has its OpenAPI
3.2 method field; `CONNECT` and extension methods appear in `additionalOperations`.

Leave catch-all registrations unannotated, or set `Hidden: true`.
Visible annotated opaque paths fail export. Hiding an operation suppresses its
metadata errors too, but does not prevent requests or remove it from `Routes()`.

Invalid metadata does not stop route execution. Export reports the first declaration
error with the route it belongs to. Run
[offline export](serving.md#export-json) before deployment to catch those errors,
invalid media types, duplicate IDs, and path conflicts rather than discovering
them on the first documentation request.

For all declaration methods, see the
[`router` API reference](https://pkg.go.dev/arkoren.dev/core/http/router).
