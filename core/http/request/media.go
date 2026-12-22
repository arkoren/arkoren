package request

import (
	"net/http"

	"arkoren.dev/foundation/problem"
)

// ErrUnsupportedMediaType is returned by [Multipart] when the request is not
// multipart/form-data. It has the same type, status and title as
// contenttype.ErrUnsupportedMediaType, which this package cannot import, so
// errors.Is matches either one against the other.
//
// Example:
//
//	failure := request.ErrUnsupportedMediaType.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrUnsupportedMediaType = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/middleware/contenttype:unsupported-media-type",
	Title:  "Unsupported Media Type",
	Detail: "The request Content-Type is not supported by this endpoint.",
	Status: http.StatusUnsupportedMediaType,
})
