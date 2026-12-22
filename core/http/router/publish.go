package router

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"arkoren.dev/core/http/router/internal/snapshot"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// defaultMedia is the media type of a body or response schema whose Media
// field is empty.
const defaultMedia = "application/json"

// problemSchema is the wire model [Operation.Problems] advertises: the
// negotiated RFC 9457 members, not Details' private Go fields or its cause.
const problemSchema = `{"type":"object","properties":{"type":{"type":"string"},"title":{"type":"string"},"status":{"type":"integer"},"detail":{"type":"string"},"instance":{"type":"string"}},"additionalProperties":true}`

// problemMedia lists the representations the router negotiates for a problem,
// each with the schema it is described by.
var problemMedia = []struct {
	media  string
	schema RawSchema
}{
	{
		media:  "application/problem+json",
		schema: RawSchema(problemSchema),
	},
	{
		media:  "application/json",
		schema: RawSchema(problemSchema),
	},
	{
		media:  "text/plain",
		schema: RawSchema(`{"type":"string"}`),
	},
}

// publication renders one merged [Operation] into the JSON-compatible members
// the exporter reads. It keeps the first declaration error, as the exporter
// reports only that one.
type publication struct {
	// value holds the operation members in OpenAPI shape. Everything in it is
	// owned by the publication: schemas and examples are rendered bytes.
	value map[string]any
	// err is the first declaration failure, reported by export with the route.
	err error
}

// publish merges operations like option layers and renders the result. It
// returns nil for no operations, which marks an unannotated registration.
// Nothing of the caller's literals is retained: schemas and examples are
// rendered immediately, so later edits of a shared variable cannot change a
// published route.
func publish(operations []Operation) *snapshot.Operation {
	if len(operations) == 0 {
		return nil
	}

	operation := options.Merge(operations)
	rendered := &publication{value: map[string]any{"responses": map[string]any{}}}

	rendered.describe(operation)
	rendered.parameters(operation.Parameters)

	body := operation.Body

	if body.Schema != nil || body.Media != "" || body.Optional || len(body.Examples) != 0 || len(body.Alternatives) != 0 {
		rendered.body(body)
	}

	explicit := rendered.responses(operation.Responses)
	rendered.problems(operation.Problems, explicit)
	rendered.security(operation.Security)

	return &snapshot.Operation{Value: rendered.value, Hidden: operation.Hidden, Err: rendered.err}
}

// fail keeps the first invalid declaration.
func (rendered *publication) fail(err error) {
	if rendered.err == nil {
		rendered.err = err
	}
}

// describe copies the descriptive scalar members; empty ones are omitted.
func (rendered *publication) describe(operation Operation) {
	for member, text := range map[string]string{
		"operationId": operation.ID,
		"summary":     operation.Summary,
		"description": operation.Description,
	} {
		if text != "" {
			rendered.value[member] = text
		}
	}

	if len(operation.Tags) != 0 {
		rendered.value["tags"] = slices.Clone(operation.Tags)
	}

	if operation.Deprecated {
		rendered.value["deprecated"] = true
	}
}

// parameters renders the parameters in their declared order. Path parameters
// are always required; location and name checks happen during export, where the
// final path is known.
func (rendered *publication) parameters(parameters []Parameter) {
	if len(parameters) == 0 {
		return
	}

	published := make([]any, 0, len(parameters))

	for _, parameter := range parameters {
		schema, err := renderSchema(parameter.Schema)
		rendered.fail(err)

		member := map[string]any{"name": parameter.Name, "in": parameter.In, "schema": schema}

		if parameter.In == "path" {
			member["required"] = true
		}

		published = append(published, member)
	}

	rendered.value["parameters"] = published
}

// body renders the request body. It is required unless declared optional.
func (rendered *publication) body(body Body) {
	member := map[string]any{}

	if !body.Optional {
		member["required"] = true
	}

	rendered.content(member, body.Media, body.Schema, body.Examples, body.Alternatives)
	rendered.value["requestBody"] = member
}

// content renders the primary representation and the alternatives under the
// content map of parent. A media type declared twice is an export error.
func (rendered *publication) content(parent map[string]any, media string, schema Schema, examples map[string]any, alternatives map[string]Representation) {
	rendered.representation(parent, cmp.Or(media, defaultMedia), Representation{Schema: schema, Examples: examples})

	for _, name := range slices.Sorted(maps.Keys(alternatives)) {
		rendered.representation(parent, name, alternatives[name])
	}
}

// representation renders one media type with its schema and named examples.
func (rendered *publication) representation(parent map[string]any, media string, representation Representation) {
	if media == "" {
		rendered.fail(fmt.Errorf("media type must not be empty"))
	}

	schema, err := renderSchema(representation.Schema)
	rendered.fail(err)

	content, ok := parent["content"].(map[string]any)

	if !ok {
		content = map[string]any{}
		parent["content"] = content
	}

	if _, declared := content[media]; declared {
		rendered.fail(fmt.Errorf("media type %q is declared twice", media))

		return
	}

	member := map[string]any{"schema": schema}

	if len(representation.Examples) != 0 {
		examples := map[string]any{}

		for _, name := range slices.Sorted(maps.Keys(representation.Examples)) {
			data, err := json.Marshal(representation.Examples[name], json.Deterministic(true))
			rendered.fail(err)

			examples[name] = map[string]any{"value": jsontext.Value(data)}
		}

		member["examples"] = examples
	}

	content[media] = member
}

// response obtains the record of one status, creating it with the standard
// status text, and records a status outside 100 to 599.
func (rendered *publication) response(status int) map[string]any {
	if status < 100 || status > 599 {
		rendered.fail(fmt.Errorf("response status %d must be 100–599", status))
	}

	responses := rendered.value["responses"].(map[string]any)
	key := strconv.Itoa(status)
	member, ok := responses[key].(map[string]any)

	if !ok {
		member = map[string]any{"description": http.StatusText(status)}
		responses[key] = member
	}

	return member
}

// responses renders the declared responses in status order, so the first
// reported error is stable. It returns the statuses whose description the
// declaration chose, which problems must not replace.
func (rendered *publication) responses(responses map[int]Response) map[int]bool {
	explicit := map[int]bool{}

	for _, status := range slices.Sorted(maps.Keys(responses)) {
		response := responses[status]
		member := rendered.response(status)

		if response.Description != "" {
			member["description"] = response.Description
			explicit[status] = true
		}

		if response.Schema != nil || response.Media != "" || len(response.Examples) != 0 || len(response.Alternatives) != 0 {
			rendered.content(member, response.Media, response.Schema, response.Examples, response.Alternatives)
		}

		rendered.headers(member, response.Headers)
	}

	return explicit
}

// headers renders response header schemas. Names compare case-insensitively,
// so two spellings of one header are an export error rather than a silent
// replacement.
func (rendered *publication) headers(response map[string]any, headers map[string]Schema) {
	if len(headers) == 0 {
		return
	}

	published := map[string]any{}
	canonical := map[string]string{}

	for _, name := range slices.Sorted(maps.Keys(headers)) {
		schema, err := renderSchema(headers[name])
		rendered.fail(err)

		key := http.CanonicalHeaderKey(name)

		if previous, declared := canonical[key]; declared {
			rendered.fail(fmt.Errorf("response header %q is declared twice (as %q and %q)", key, previous, name))

			continue
		}

		canonical[key] = name
		published[name] = map[string]any{"schema": schema}
	}

	response["headers"] = published
}

// problems adds each problem's negotiated representations at its status. A
// description or media type the declaration already chose stays; otherwise the
// problem's title describes the status.
func (rendered *publication) problems(problems []problem.Details, explicit map[int]bool) {
	for _, details := range problems {
		status := cmp.Or(details.Status(), http.StatusInternalServerError)
		member := rendered.response(status)

		if !explicit[status] {
			member["description"] = cmp.Or(details.Title(), http.StatusText(status))
		}

		for _, negotiated := range problemMedia {
			content, _ := member["content"].(map[string]any)

			if _, declared := content[negotiated.media]; declared {
				continue
			}

			rendered.representation(member, negotiated.media, Representation{Schema: negotiated.schema})
		}
	}
}

// security renders the alternatives in order. Each requirement copies its
// scopes, and scheme names are checked against the document during export.
func (rendered *publication) security(requirements []Requirement) {
	if len(requirements) == 0 {
		return
	}

	published := make([]any, 0, len(requirements))

	for _, requirement := range requirements {
		published = append(published, map[string]any{requirement.Name: append([]string{}, requirement.Scopes...)})
	}

	rendered.value["security"] = published
}
