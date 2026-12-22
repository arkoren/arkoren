package ratelimit

import (
	"net/http"

	"arkoren.dev/foundation/problem"
)

// ErrRateLimited is returned when a request exceeds its configured limit.
//
// Example:
//
//	failure := ratelimit.ErrRateLimited.Derive({
//		Detail: "The request cannot be completed.",
//	})
//	_ = failure.Status()
var ErrRateLimited = problem.New({
	Type:   "tag:arkoren.dev,2026-09:core:http/middleware/ratelimit:rate-limited",
	Title:  "Too Many Requests",
	Detail: "Rate limit exceeded. Please slow down and retry later.",
	Status: http.StatusTooManyRequests,
})
