package asyncapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"regexp"
	"slices"
)

// idPattern is the shape of a component identifier: nonempty and safe inside a
// JSON reference. It excludes slashes, escapes, whitespace and template syntax.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// draft stores a mutable JSON object and its first error while a document, or
// one of its graph nodes, is being captured. Only captured JSON values enter the
// graph, so publication never retains caller-owned examples. Drafts are private
// to [New]: callers hand over complete literals, and nothing mutable escapes.
type draft struct {
	// object contains the JSON members of this graph node.
	object map[string]any

	// err preserves the first invalid declaration on this draft; later
	// declarations are still captured so the report depends only on the input.
	err error
}

// fail keeps the first construction error without suppressing later work. Nil
// errors leave the current diagnostic unchanged.
func (draft *draft) fail(err error) {
	if draft.err == nil {
		draft.err = err
	}
}

// validateID accepts only nonempty, JSON-reference-safe component identifiers.
func validateID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("invalid id %q: use letters, digits, dots, underscores or hyphens", id)
	}

	return nil
}

// insert captures a graph child by encoding it immediately. This detaches every
// owned container from the literal that described it.
func (draft *draft) insert(collection, id string, child draft) {
	draft.fail(child.err)
	draft.fail(validateID(id))

	items := draft.object[collection].(map[string]any)

	if _, exists := items[id]; exists {
		draft.fail(fmt.Errorf("duplicate %s id %q", collection, id))

		return
	}

	data, err := json.Marshal(child.object, json.Deterministic(true))
	draft.fail(err)

	items[id] = jsontext.Value(data)
}

// bindings captures every per-level protocol binding object in protocol order.
// A binding map cannot repeat a protocol, so unlike a sequence of declarations
// it needs no duplicate check; the protocol name is validated like an ID.
func (draft *draft) bindings(bindings map[string]RawObject) {
	members := draft.object["bindings"].(map[string]any)

	for _, protocol := range slices.Sorted(maps.Keys(bindings)) {
		value, err := captureObject(bindings[protocol])
		draft.fail(err)
		draft.fail(validateID(protocol))

		members[protocol] = value
	}
}

// references records local reference objects and detects duplicate IDs. Inputs
// are converted immediately, retaining no slices. An empty list sets nothing, so
// the member stays absent from the exported node.
func (draft *draft) references(member, prefix string, ids []string) {
	if len(ids) == 0 {
		return
	}

	items := make([]any, 0, len(ids))
	seen := make(map[string]bool, len(ids))

	for _, id := range ids {
		draft.fail(validateID(id))

		reference := prefix + id

		if seen[reference] {
			draft.fail(fmt.Errorf("duplicate %s reference %q", member, id))
		}

		seen[reference] = true
		items = append(items, map[string]any{"$ref": reference})
	}

	draft.object[member] = items
}

// text stores a human-readable member only when it is set, so an empty string
// and an omitted one are the same declaration.
func (draft *draft) text(member, value string) {
	if value != "" {
		draft.object[member] = value
	}
}
