package request

import (
	"context"
	"errors"
	"io"
	"net/http"

	"arkoren.dev/core/http/internal/bodysize"
	"arkoren.dev/core/options"
	"arkoren.dev/foundation/problem"
)

// ErrBodyTooLarge is returned when the request body exceeds
// the maximum allowed size. Arkoren exposes this
// condition as a problem response so handlers can return it directly.
//
// Example:
//
//	failure := request.ErrBodyTooLarge.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrBodyTooLarge = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/request:body-too-large",
	Title:  "Payload Too Large",
	Detail: "The request body exceeds the allowed size.",
	Status: http.StatusRequestEntityTooLarge,
})

// ErrInvalidJSON is returned when the request body cannot be decoded as JSON.
//
// Example:
//
//	failure := request.ErrInvalidJSON.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrInvalidJSON = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/request:invalid-json",
	Title:  "Invalid JSON request body",
	Detail: "The request body must contain valid JSON.",
	Status: http.StatusBadRequest,
})

// ErrInvalidXML is returned when the request body cannot be decoded as XML.
//
// Example:
//
//	failure := request.ErrInvalidXML.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrInvalidXML = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/request:invalid-xml",
	Title:  "Invalid XML request body",
	Detail: "The request body must contain valid XML.",
	Status: http.StatusBadRequest,
})

// ErrValidationFailed is the problem for a body or value that fails schema
// validation. It is the base for [ValidationProblem], which adds the
// violations as the "errors" member keyed by JSON Pointer. Match it with
// errors.Is.
//
// Example:
//
//	failure := request.ErrValidationFailed.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrValidationFailed = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/request:validation-failed",
	Title:  "Validation failed",
	Status: http.StatusUnprocessableEntity,
})

// ErrStrictUnsupported is returned by [Bytes], [String], [XML], [ParseXML]
// and [ValidateXML] when they are given [BodyOptions.Strict]. Raw bodies have
// no members to reject and Arkoren does not provide a strict XML decoder. The
// check runs before the body is read, so the body stays unconsumed.
//
// Example:
//
//	_, err := request.XML[Feed](r, {
//		Strict: true,
//	})
//	if errors.Is(err, request.ErrStrictUnsupported) {
//		return err // choose a supported decoder option rather than reporting bad input
//	}
//	return err
var ErrStrictUnsupported = errors.New("request: Strict is not supported for XML, Bytes and String bodies")

// BodyOptions changes how one call reads and decodes a request body. Every
// field is optional and its zero value is the default. When a call receives
// several literals, each non-zero field of a later one replaces the earlier
// value (see [options.Merge]); a field cannot be reset to zero.
// Without options unknown JSON members are ignored and reads are limited to
// the size in the request context (bodylimit middleware), or [DefaultMaxBodySize].
// Options do not remove a ceiling already enforced by the request body's reader.
//
// Example:
//
//	input, err := request.JSON[CreateUser](r, {
//		Strict:  true,
//		MaxSize: 1 << 20,
//	})
//	if err != nil {
//		return err
//	}
//	_ = input
type BodyOptions struct {
	// Strict makes JSON decoding reject members the target type does not
	// define. The violations surface as "unknown" violations from
	// [ValidateJSON] and [ParseJSON]. It is not supported for XML, [Bytes] or
	// [String]: those return [ErrStrictUnsupported] before reading the body.
	// The default is false.
	Strict bool

	// MaxSize limits the body to that many bytes for this call, overriding both
	// the limit in the request context (the bodylimit middleware) and
	// [DefaultMaxBodySize]. A larger read fails with [ErrBodyTooLarge]. Zero,
	// the default, uses the context limit, else [DefaultMaxBodySize]. Exactly -1
	// adds no per-call limit and ignores the context limit and
	// [DefaultMaxBodySize]; use it only where memory use is bounded some other
	// way, because a hostile client can otherwise exhaust server memory. Any
	// other negative value counts as zero, so a miscalculated size never removes
	// the limit. No value can raise or remove a ceiling already enforced by an upstream
	// [http.MaxBytesReader]. The limit bounds input bytes read, not the total
	// memory required by the decoded value. A limit of zero bytes, which allowed
	// only an empty body, cannot be requested.
	MaxSize int64
}

// bodyConfig is the resolved form of [BodyOptions] that the readers use.
type bodyConfig struct {
	// strict rejects unknown JSON members.
	strict bool

	// unlimited adds no per-call cap; an upstream reader's ceiling still holds.
	unlimited bool

	// sized reports whether maxSize was given explicitly and so overrides the
	// limit in the request context.
	sized bool

	// maxSize is the explicit byte limit when sized is set; zero allows only an
	// empty body, which [Multipart] can request.
	maxSize int64
}

// MaxBodySizeFromContext returns the limit stored in ctx by the bodylimit
// middleware (arkoren.dev/core/http/middleware/bodylimit) and whether there
// is one. When ok is false, bodies are limited to [DefaultMaxBodySize].
//
// Example:
//
//	limit, ok := request.MaxBodySizeFromContext(r.Context())
//	if !ok {
//		limit = request.DefaultMaxBodySize
//	}
//	_ = limit
func MaxBodySizeFromContext(ctx context.Context) (int64, bool) {
	return bodysize.FromContext(ctx)
}

// newBodyConfig merges layers and resolves them to the limit rules the readers
// apply: a positive MaxSize is explicit, -1 is unlimited, and zero or
// any other negative value leaves the context limit in charge.
func newBodyConfig(layers []BodyOptions) bodyConfig {
	settings := options.Merge(layers)

	return bodyConfig{
		strict:    settings.Strict,
		unlimited: settings.MaxSize == -1,
		sized:     settings.MaxSize > 0,
		maxSize:   settings.MaxSize,
	}
}

// body returns the request body, capped at the resolved limit: an explicit
// [BodyOptions.MaxSize], else the limit in the request context, else
// [DefaultMaxBodySize]. An unlimited config returns the body as is. Closing the result closes the original
// body. A nil body, as produced by http.NewRequest with no input, is treated
// as http.NoBody without mutating the request.
func (config bodyConfig) body(request *http.Request) io.ReadCloser {
	if request.Body == nil {
		return http.NoBody
	}

	if config.unlimited {
		return request.Body
	}

	maxSize := config.maxSize

	if !config.sized {
		var ok bool

		if maxSize, ok = MaxBodySizeFromContext(request.Context()); !ok {
			maxSize = DefaultMaxBodySize
		}
	}

	return http.MaxBytesReader(nil, request.Body, maxSize)
}

// overLimit reports whether err comes from a body size limit, including an
// [http.MaxBytesReader] applied by middleware.
func overLimit(err error) bool {
	_, ok := errors.AsType[*http.MaxBytesError](err)

	return ok
}

// DefaultMaxBodySize is the body limit when neither [BodyOptions.MaxSize] nor
// the bodylimit middleware gives one (10 MiB). It is a sensible ceiling for
// JSON APIs; raise it explicitly for uploads or opt out with a -1
// [BodyOptions.MaxSize].
//
// Example:
//
//	data, err := request.Bytes(r, {
//		MaxSize: request.DefaultMaxBodySize,
//	})
//	if err != nil {
//		return err
//	}
//	_ = data
const DefaultMaxBodySize int64 = 10 << 20 // 10 MiB

// Bytes reads the request body and returns it as a byte slice. The body is
// consumed and cannot be read again. A body over the [BodyOptions.MaxSize] limit
// returns [ErrBodyTooLarge]. [BodyOptions.Strict] returns [ErrStrictUnsupported]
// without reading.
// Operational failures and problems already supplied by the reader retain
// their identity rather than being reclassified from an underlying cause.
//
// Example:
//
//	data, err := request.Bytes(r, {
//		MaxSize: 1 << 20,
//	})
//	if err != nil {
//		return err
//	}
//	_ = data
func Bytes(request *http.Request, layers ...BodyOptions) ([]byte, error) {
	config := newBodyConfig(layers)

	if config.strict {
		return nil, ErrStrictUnsupported
	}

	data, err := io.ReadAll(config.body(request))

	if err != nil {
		_, classified := errors.AsType[problem.Details](err)

		if !classified && overLimit(err) {
			return nil, ErrBodyTooLarge
		}

		return nil, err
	}

	return data, nil
}

// String reads the request body and returns it as a string without UTF-8
// validation. It follows the rules of [Bytes], including the size limit and
// [ErrStrictUnsupported].
//
// Example:
//
//	text, err := request.String(r, {
//		MaxSize: 4096,
//	})
//	if err != nil {
//		return err
//	}
//	_ = text
func String(request *http.Request, layers ...BodyOptions) (string, error) {
	data, err := Bytes(request, layers...)

	if err != nil {
		return "", err
	}

	return string(data), nil
}
