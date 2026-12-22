package problem

import (
	"cmp"
	"maps"
	"net/http"
	"net/textproto"
	"slices"
)

// Options holds the optional members of a [Details] value. A field that is the
// zero value is not set: it leaves the member of the earlier layer, or of the
// derived base, as it is. [New] and [Details.Derive] merge their layers from
// first to last, so the last layer that sets a field wins.
//
// Extensions and Headers are replaced whole and are never joined with an
// earlier value: to add one extension to an inherited set, copy the set into
// the new literal. An empty map counts as unset. Because the zero value means
// "not set", a layer cannot clear a cause, a header or an extension; derive from
// a base that never had them instead.
//
// Example:
//
//	var ErrMissing = problem.New({
//		Status: http.StatusNotFound,
//		Title:  "Order missing",
//	})
//
//	failure := ErrMissing.Derive({
//		Detail: "No order 42.",
//		Extensions: {
//			"order_id": 42,
//		},
//	})
//	_ = failure.Detail()
type Options struct {
	// Type is the problem-type URI reference. [New] defaults it to about:blank;
	// it is stored without validation.
	Type string
	// Title summarizes the category rather than one occurrence. [New] defaults
	// an empty title to the phrase of the final status; [Details.Derive] keeps
	// an inherited title even when Status changes.
	Title string
	// Status is the advisory HTTP status. [New] defaults zero to 500. It is
	// stored without validation; only ServeHTTP renders a value outside
	// 100 to 999 as 500.
	Status int
	// Detail explains one occurrence. Empty is omitted from JSON.
	Detail string
	// Instance identifies one occurrence by URI reference. Empty omits the JSON
	// member until HTTP rendering supplies the request path.
	Instance string
	// Extensions holds the flattened extension members. The outer map is
	// copied; nested values are retained, not cloned, and unsupported JSON
	// values fail at encoding time.
	Extensions map[string]any
	// Headers holds the response headers. Keys are canonicalized and the outer
	// map and its slices are copied. Headers never become JSON members, and
	// ServeHTTP owns Content-Type regardless of this field.
	Headers http.Header
	// Cause is retained for [errors.Is] and [errors.As] traversal. It never
	// becomes a JSON member and is not copied.
	Cause error
}

// New returns the problem described by layers, merged first to last, with the
// defaults applied afterwards: zero status becomes 500, an empty type becomes
// about:blank, then an empty title becomes the phrase of the final status. With
// no layers it returns the plain 500 problem.
//
// Outer extension maps and header slices are copied, so the caller can keep
// editing the literal without changing the published value. Nested extension
// values stay shared.
//
// Example:
//
//	var ErrMissing = problem.New({
//		Status: http.StatusNotFound,
//	})
//	_ = ErrMissing.Title() // "Not Found"
func New(layers ...Options) Details {
	return (Details{}).Derive(layers...).defaultStandardMembers()
}

// Derive returns a copy of the problem with the fields set by layers replaced,
// merged first to last. It applies no defaults: stored members, including an
// inherited title or a decoded absent status, are preserved unless a layer sets
// them. Extensions and Headers replace the inherited ones whole, and a cause
// can be replaced but not cleared; see [Options].
//
// The receiver is never modified. Outer extension maps and header slices of the
// layers are copied; nested extension values stay shared.
//
// Example:
//
//	failure := problem.NotFound().Derive({
//		Detail: "No order 42.",
//	})
//	_ = failure.Detail()
func (problem Details) Derive(layers ...Options) Details {
	for _, layer := range layers {
		problem.data.Type = cmp.Or(layer.Type, problem.data.Type)
		problem.data.Title = cmp.Or(layer.Title, problem.data.Title)
		problem.data.Detail = cmp.Or(layer.Detail, problem.data.Detail)
		problem.data.Instance = cmp.Or(layer.Instance, problem.data.Instance)

		if layer.Status != 0 {
			problem.data.Status = layer.Status
		}

		if len(layer.Extensions) > 0 {
			problem.data.Additional = maps.Clone(layer.Extensions)
		}

		if len(layer.Headers) > 0 {
			problem.headers = canonicalHeaders(layer.Headers)
		}

		if layer.Cause != nil {
			problem.err = layer.Cause
		}
	}

	return problem
}

// canonicalHeaders returns an independent copy of headers with canonicalized
// keys. Keys without values are dropped, and values of keys that canonicalize
// alike are appended in map order within one key, which only matters for
// callers that spell one header two ways.
func canonicalHeaders(headers http.Header) http.Header {
	result := make(http.Header, len(headers))

	for name, values := range headers {
		if len(values) == 0 {
			continue
		}

		key := textproto.CanonicalMIMEHeaderKey(name)
		result[key] = append(result[key], slices.Clone(values)...)
	}

	return result
}
