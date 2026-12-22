package router_test

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/problem"
)

// TestMetadataFailureDoesNotChangeRuntime checks declaration errors,
// handler execution, trailing slash matching and error-cause preservation.
func TestMetadataFailureDoesNotChangeRuntime(t *testing.T) {
	t.Parallel()

	cause := errors.New("schema unavailable")
	routes := router.New()
	routes.Get("/users", metadataHandler, router.Operation{
		Body: {
			Schema: failedSchema{err: cause},
		},
	})

	response := routes.Record(httptest.NewRequest(http.MethodGet, "/users/", nil))
	t.Cleanup(func() {
		_ = response.Body.Close() // In-memory test response has no close failure.
	})

	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("metadata changed runtime: %d", response.StatusCode)
	}

	_, err := routes.OpenAPI("Test", "1")

	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "GET /users") {
		t.Fatalf("sticky contextual cause: %v", err)
	}
}

// TestOpenAPIProblemMatchesNegotiatedRepresentations checks wire-model
// metadata without serializing Details' Go structure or private error cause.
func TestOpenAPIProblemMatchesNegotiatedRepresentations(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/missing", func(http.ResponseWriter, *http.Request) error {
		return problem.NotFound()
	}, router.Operation{
		Problems: {
			problem.NotFound(),
		},
	})

	operation := exportedOperation(t, routes, "/missing", "get")
	response := operation["responses"].(map[string]any)["404"].(map[string]any)
	content := response["content"].(map[string]any)

	if len(content) != 3 || content["application/problem+xml"] != nil {
		t.Fatalf("negotiation metadata: %v", content)
	}

	for _, media := range []string{"application/problem+json", "application/json", "text/plain"} {
		request := httptest.NewRequest(http.MethodGet, "/missing", nil)
		request.Header.Set("Accept", media)

		recorder := httptest.NewRecorder()

		routes.ServeHTTP(recorder, request)

		if !strings.HasPrefix(recorder.Header().Get("Content-Type"), media) {
			t.Fatalf("%s negotiation: %v", media, recorder.Header())
		}
	}
}

// TestOperationAllRegistrationsMergeOperations runs the same merge assertion
// through every registration API: a later operation replaces the fields it sets
// and keeps the rest of an earlier one.
func TestOperationAllRegistrationsMergeOperations(t *testing.T) {
	t.Parallel()

	base := router.Operation{
		Summary:     "base",
		Description: "kept",
	}
	override := router.Operation{
		Summary: "override",
	}

	registrations := []func(*router.Router){
		func(routes *router.Router) { routes.Get("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Head("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Post("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Put("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Patch("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Delete("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Connect("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Options("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Trace("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Query("/x", metadataHandler, base, override) },
		func(routes *router.Router) { routes.Method("COPY", "/x", metadataHandler, base, override) },
		func(routes *router.Router) {
			routes.Methods([]string{"GET", "HEAD"}, "/x", metadataHandler, base, override)
		},
		func(routes *router.Router) { routes.Any("/x", metadataHandler, base, override) },
	}

	for _, register := range registrations {
		routes := router.New()
		register(routes)

		data, err := routes.OpenAPI("Test", "1")

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Contains(data, []byte(`"summary":"override"`)) ||
			!bytes.Contains(data, []byte(`"description":"kept"`)) ||
			bytes.Contains(data, []byte(`"summary":"base"`)) {
			t.Fatalf("operations were not merged: %s", data)
		}
	}
}

// TestOperationLaterListsReplaceEarlierLists verifies lists and maps are
// replaced whole, never joined, so joining stays the caller's explicit choice.
func TestOperationLaterListsReplaceEarlierLists(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Tags: {
			"first",
			"second",
		},
		Responses: {
			http.StatusOK:       {},
			http.StatusAccepted: {},
		},
	}, router.Operation{
		Tags: {
			"third",
		},
		Responses: {
			http.StatusNoContent: {},
		},
	})

	operation := exportedOperation(t, routes, "/x", "get")
	tags := operation["tags"].([]any)
	responses := operation["responses"].(map[string]any)

	if len(tags) != 1 || tags[0] != "third" || len(responses) != 1 || responses["204"] == nil {
		t.Fatalf("lists were joined: tags %v, responses %v", tags, responses)
	}
}

// TestOperationHiddenCannotBeResetByLaterOperation documents that a later
// literal cannot clear a flag, like every option layer.
func TestOperationHiddenCannotBeResetByLaterOperation(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Hidden: true,
	}, router.Operation{
		Summary: "later",
	})

	if len(exportedDocument(t, routes)["paths"].(map[string]any)) != 0 {
		t.Fatal("later operation revealed a hidden route")
	}
}

// TestOperationNilSliceOmitsMetadata checks that expanding an empty list of
// operations leaves the route unannotated.
func TestOperationNilSliceOmitsMetadata(t *testing.T) {
	t.Parallel()

	var operations []router.Operation
	routes := router.New()
	routes.Get("/x", metadataHandler, operations...)

	if len(exportedDocument(t, routes)["paths"].(map[string]any)) != 0 {
		t.Fatal("empty operation list added metadata")
	}
}

// TestOperationPublicationDetachesSchemasExamplesAndLists mutates every
// caller-owned input of a shared Operation variable after registration and
// verifies the captured document is unchanged.
func TestOperationPublicationDetachesSchemasExamplesAndLists(t *testing.T) {
	t.Parallel()

	routes := router.New()
	schema := router.RawSchema(`{"const":9007199254740993,"$ref":"https://example.invalid/schema"}`)
	tags := []string{"original"}
	example := map[string]string{"name": "Ada"}
	operation := router.Operation{
		Tags: tags,
		Body: {
			Schema: schema,
			Examples: {
				"user": example,
			},
		},
		Responses: {
			http.StatusOK: {},
		},
		Parameters: {
			{
				Name:   "q",
				In:     "query",
				Schema: schema,
			},
		},
	}
	routes.Post("/users", metadataHandler, operation)

	before, err := routes.OpenAPI("Users", "1")

	if err != nil {
		t.Fatal(err)
	}

	schema[0] = '!'
	tags[0] = "changed"
	example["name"] = "Grace"
	operation.Summary = "late"
	operation.Hidden = true
	operation.Responses[http.StatusAccepted] = router.Response{}
	operation.Parameters[0].Name = "late"
	operation.Body.Schema = router.RawSchema(`false`)

	after, err := routes.OpenAPI("Users", "1")

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) || !bytes.Contains(after, []byte(`9007199254740993`)) {
		t.Fatalf("publication changed or numeric schema lost: %s", after)
	}
}

// TestOperationMediaResponsesAndBodylessResponse checks alternative media types
// and header declarations without inventing bodies for status-only responses.
func TestOperationMediaResponsesAndBodylessResponse(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/users", metadataHandler, router.Operation{
		Body: {
			Schema: router.RawSchema(`true`),
			Alternatives: {
				"text/plain": {
					Schema: router.RawSchema(`{"type":"string"}`),
				},
			},
		},
		Responses: {
			http.StatusOK: {
				Description: "A user",
				Schema:      router.RawSchema(`{"type":"object"}`),
				Alternatives: {
					"text/plain": {
						Schema: router.RawSchema(`{"type":"string"}`),
					},
				},
				Headers: {
					"X-Request-ID": router.RawSchema(`{"type":"string"}`),
				},
			},
			http.StatusNoContent: {},
		},
	})

	operation := exportedOperation(t, routes, "/users", "post")
	body := operation["requestBody"].(map[string]any)

	if body["required"] != true || len(body["content"].(map[string]any)) != 2 {
		t.Fatalf("body: %v", body)
	}

	responses := operation["responses"].(map[string]any)
	response := responses["200"].(map[string]any)

	if response["description"] != "A user" || len(response["content"].(map[string]any)) != 2 {
		t.Fatalf("response: %v", response)
	}

	if response["headers"].(map[string]any)["X-Request-ID"] == nil {
		t.Fatal("missing response header")
	}

	if responses["204"].(map[string]any)["content"] != nil {
		t.Fatal("body fabricated for bodyless response")
	}
}

// TestOperationBodyIsRequiredUnlessOptional checks the document flag of a body.
func TestOperationBodyIsRequiredUnlessOptional(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/required", metadataHandler, router.Operation{
		Body: {
			Schema: router.RawSchema(`true`),
		},
	})
	routes.Post("/optional", metadataHandler, router.Operation{
		Body: {
			Schema:   router.RawSchema(`true`),
			Optional: true,
		},
	})

	required := exportedOperation(t, routes, "/required", "post")["requestBody"].(map[string]any)
	optional := exportedOperation(t, routes, "/optional", "post")["requestBody"].(map[string]any)

	if required["required"] != true || optional["required"] != nil {
		t.Fatalf("required = %v, optional = %v", required["required"], optional["required"])
	}
}

// TestOperationMediaDefaultsToJSON checks that an empty Media is JSON and that
// an explicit Media replaces it for the schema.
func TestOperationMediaDefaultsToJSON(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Responses: {
			http.StatusOK: {
				Schema: router.RawSchema(`true`),
			},
			http.StatusCreated: {
				Media:  "text/plain",
				Schema: router.RawSchema(`true`),
			},
		},
	})

	responses := exportedOperation(t, routes, "/x", "get")["responses"].(map[string]any)
	ok := responses["200"].(map[string]any)["content"].(map[string]any)
	created := responses["201"].(map[string]any)["content"].(map[string]any)

	if ok["application/json"] == nil || len(ok) != 1 || created["text/plain"] == nil || len(created) != 1 {
		t.Fatalf("ok = %v, created = %v", ok, created)
	}
}

// TestOperationRepeatedMediaTypeRejected reports the same media type declared
// both as the primary representation and as an alternative.
func TestOperationRepeatedMediaTypeRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Responses: {
			http.StatusOK: {
				Schema: router.RawSchema(`true`),
				Alternatives: {
					"application/json": {
						Schema: router.RawSchema(`true`),
					},
				},
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Fatalf("error: %v", err)
	}
}

// TestOperationResponseExamplesAreCaptured checks named examples on responses.
func TestOperationResponseExamplesAreCaptured(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Responses: {
			http.StatusOK: {
				Schema: router.RawSchema(`true`),
				Examples: {
					"sample": map[string]int{"n": 1},
				},
			},
		},
	})

	response := exportedOperation(t, routes, "/x", "get")["responses"].(map[string]any)["200"].(map[string]any)
	content := response["content"].(map[string]any)["application/json"].(map[string]any)
	example := content["examples"].(map[string]any)["sample"].(map[string]any)

	if example["value"].(map[string]any)["n"] != float64(1) {
		t.Fatalf("example: %v", example)
	}
}

// TestOperationExplicitResponseWinsOverProblem checks that a problem at a
// declared status adds its media types without replacing the description.
func TestOperationExplicitResponseWinsOverProblem(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/x", metadataHandler, router.Operation{
		Responses: {
			http.StatusNotFound: {
				Description: "No such user",
				Schema:      router.RawSchema(`{"type":"string"}`),
			},
			http.StatusBadRequest: {},
		},
		Problems: {
			problem.NotFound(),
			problem.BadRequest(),
		},
	})

	responses := exportedOperation(t, routes, "/x", "get")["responses"].(map[string]any)
	notFound := responses["404"].(map[string]any)
	content := notFound["content"].(map[string]any)

	if notFound["description"] != "No such user" || len(content) != 3 || content["application/json"].(map[string]any)["schema"].(map[string]any)["type"] != "string" {
		t.Fatalf("explicit response was replaced: %v", notFound)
	}

	if responses["400"].(map[string]any)["description"] != problem.BadRequest().Title() {
		t.Fatalf("problem title was not used: %v", responses["400"])
	}
}

// TestOperationResponseHeaderSpellingsConflict verifies two spellings of one
// HTTP header in a response are reported rather than silently merged, while
// the descriptive metadata never changes a runtime header.
func TestOperationResponseHeaderSpellingsConflict(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/headers", metadataHandler, router.Operation{
		Responses: {
			http.StatusOK: {
				Headers: {
					"X-Limit": router.RawSchema(`{"type":"integer"}`),
					"x-limit": router.RawSchema(`{"type":"string"}`),
				},
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "declared twice") {
		t.Fatalf("error = %v, want a duplicate header declaration", err)
	}

	if got := serve(routes, http.MethodGet, "/headers").Header().Get("X-Limit"); got != "" {
		t.Fatalf("descriptive metadata changed runtime header: %q", got)
	}
}

// TestOperationResponseHeaderDoesNotFoldInvalidUnicodeName verifies HTTP's ASCII
// case folding cannot erase an invalid Unicode header through a valid name that
// happens to have the same Unicode case fold.
func TestOperationResponseHeaderDoesNotFoldInvalidUnicodeName(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/headers", metadataHandler, router.Operation{
		Responses: {
			http.StatusOK: {
				Headers: {
					"X-K":      router.RawSchema(`true`),
					"X-\u212a": router.RawSchema(`true`),
				},
			},
		},
	})

	_, err := routes.OpenAPI("Headers", "1")

	if err == nil || !strings.Contains(err.Error(), "invalid response header") {
		t.Fatalf("error = %v, want invalid response header", err)
	}
}

// TestOperationExamplesAreCapturedWithoutEvaluation permits a descriptive
// example that does not satisfy its schema while capturing its JSON value.
func TestOperationExamplesAreCapturedWithoutEvaluation(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/users", metadataHandler, router.Operation{
		Body: {
			Schema: router.RawSchema(`false`),
			Examples: {
				"sample": "not validated",
			},
		},
	})

	operation := exportedOperation(t, routes, "/users", "post")
	content := operation["requestBody"].(map[string]any)["content"].(map[string]any)
	example := content["application/json"].(map[string]any)["examples"].(map[string]any)["sample"].(map[string]any)

	if example["value"] != "not validated" {
		t.Fatalf("example: %v", example)
	}
}

// TestOperationInvalidExampleEncodingFails checks that an example that cannot
// be encoded as JSON is an export error.
func TestOperationInvalidExampleEncodingFails(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/users", metadataHandler, router.Operation{
		Body: {
			Schema: router.RawSchema(`true`),
			Examples: {
				"sample": make(chan int),
			},
		},
	})

	if _, err := routes.OpenAPI("Test", "1"); err == nil {
		t.Fatal("example encoding error was ignored")
	}
}

// TestOperationInvalidMediaTypeRejected checks the supported envelope's
// media-type boundary, independently from raw JSON Schema syntax.
func TestOperationInvalidMediaTypeRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/users", metadataHandler, router.Operation{
		Body: {
			Media:  "not-a-media-type",
			Schema: router.RawSchema(`true`),
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "media type") {
		t.Fatalf("error: %v", err)
	}
}

// TestOperationBodyWithoutSchemaRejected checks that a body that sets only
// options still needs a schema.
func TestOperationBodyWithoutSchemaRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Post("/users", metadataHandler, router.Operation{
		Body: {
			Optional: true,
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "schema is nil") {
		t.Fatalf("error: %v", err)
	}
}

// TestOperationInvalidStatusRejected checks status validation next to a valid
// response.
func TestOperationInvalidStatusRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/users", metadataHandler, router.Operation{
		Responses: {
			0: {
				Description: "bad",
			},
			http.StatusOK: {
				Description: "good",
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "response status") {
		t.Fatalf("error: %v", err)
	}
}

// TestOperationMissingFinalPathParameterRejected checks declarations against
// the final route rather than allowing stale parameter names in output.
func TestOperationMissingFinalPathParameterRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/users/{id}", metadataHandler, router.Operation{
		Parameters: {
			{
				Name:   "other",
				In:     "path",
				Schema: router.RawSchema(`true`),
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "absent from final path") {
		t.Fatalf("error: %v", err)
	}
}

// TestOperationDuplicateHeaderParameterRejected honors header case-insensitivity.
func TestOperationDuplicateHeaderParameterRejected(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/users", metadataHandler, router.Operation{
		Parameters: {
			{
				Name:   "X-ID",
				In:     "header",
				Schema: router.RawSchema(`true`),
			},
			{
				Name:   "x-id",
				In:     "header",
				Schema: router.RawSchema(`true`),
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "duplicate parameter") {
		t.Fatalf("error: %v", err)
	}
}

// TestOpenAPISecurityRequiresExplicitSchemes rejects implicit policy inference.
func TestOpenAPISecurityRequiresExplicitSchemes(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/users", metadataHandler, router.Operation{
		Security: {
			{
				Name: "bearer",
			},
		},
	})

	_, err := routes.OpenAPI("Test", "1")

	if err == nil || !strings.Contains(err.Error(), "undefined security scheme") {
		t.Fatalf("error: %v", err)
	}
}

// TestOpenAPISecurityListsAlternatives checks that each requirement is an
// alternative, in order, with its scopes copied.
func TestOpenAPISecurityListsAlternatives(t *testing.T) {
	t.Parallel()

	routes := router.New()
	routes.Get("/users", metadataHandler, router.Operation{
		Security: {
			{
				Name: "bearer",
			},
			{
				Name: "key",
			},
		},
	})

	data, err := routes.OpenAPI("Test", "1", router.OpenAPIOptions{
		SecuritySchemes: {
			"bearer": router.RawSchema(`{"type":"http","scheme":"bearer"}`),
			"key":    router.RawSchema(`{"type":"apiKey","name":"X-Key","in":"header"}`),
		},
	})

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(data, []byte(`"security":[{"bearer":[]},{"key":[]}]`)) {
		t.Fatalf("security: %s", data)
	}
}

// TestOpenAPIExampleSortsMapKeys keeps exported documents byte-stable between
// builds and processes: examples are captured as raw JSON, which the sorted
// document export does not reorder. Each round declares a fresh route.
func TestOpenAPIExampleSortsMapKeys(t *testing.T) {
	t.Parallel()

	example := map[string]string{"f": "6", "e": "5", "d": "4", "c": "3", "b": "2", "a": "1"}

	for range 20 {
		routes := router.New()
		routes.Post("/users", metadataHandler, router.Operation{
			Body: {
				Schema: router.RawSchema(`true`),
				Examples: {
					"user": example,
				},
			},
		})

		data, err := routes.OpenAPI("Users", "1")

		if err != nil {
			t.Fatal(err)
		}

		if !bytes.Contains(data, []byte(`{"a":"1","b":"2","c":"3","d":"4","e":"5","f":"6"}`)) {
			t.Fatalf("example keys are not sorted: %s", data)
		}
	}
}
