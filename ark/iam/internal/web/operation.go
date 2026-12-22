package web

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/middleware/contenttype"
	"arkoren.dev/core/http/request"
	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/problem"
)

// Problem groups shared by the operations of the module. A handler's operation
// passes every group it needs to one [Problems] call, so statuses that several
// groups share (403, for example) are described together.
var (
	// BodyProblems lists the failures of every handler wrapped in [RequireJSON] that
	// reads a body with [Parse]: another media type (415), malformed JSON (400),
	// an oversized body (413) and a body that violates its schema (422).
	BodyProblems = []problem.Details{contenttype.ErrUnsupportedMediaType, request.ErrInvalidJSON, request.ErrBodyTooLarge, request.ErrValidationFailed}

	// ContentProblems lists the one failure of a handler that is wrapped in
	// [RequireJSON] but reads no body: a POST or PUT whose Content-Type is not
	// application/json is 415 even with an empty body.
	ContentProblems = []problem.Details{contenttype.ErrUnsupportedMediaType}

	// SessionProblems lists the failure of a handler that needs a browser session: an
	// anonymous request, or one authenticated by a bearer token, is 401.
	SessionProblems = []problem.Details{auth.ErrUnauthenticated}

	// FreshProblems lists the failures of a handler that needs a browser session and
	// a fresh login ([Fresh]): the 401 of [SessionProblems] and the two 403 answers of
	// the guard, a step-up that the client can confirm and a session too old
	// for a user with no method to confirm it.
	FreshProblems = []problem.Details{auth.ErrUnauthenticated, auth.ErrStepUpRequired, auth.ErrNoStepUpMethod}

	// VerifiedProblems lists the 403 of a handler that gates on a verified email.
	VerifiedProblems = []problem.Details{ErrEmailUnverified}
)

// SetCookie describes the Set-Cookie header the session middleware adds when a
// handler changes the session: every handler that logs in, confirms or ends a
// session sets it on its success responses, with the session ID re-issued. The
// cookie's name and attributes belong to the session middleware.
var SetCookie = router.RawSchema(`{"type":"string","description":"The session cookie, re-issued with a new session ID. Its name and attributes belong to the session middleware."}`)

// RetryAfter describes the Retry-After header of a 429 answer: the seconds
// until another attempt is counted.
var RetryAfter = router.RawSchema(`{"type":"integer","description":"Seconds until another attempt is counted."}`)

// Problems returns operation with the problems of all groups declared. The
// groups are merged by status: the response description of a status lists each
// problem's title with its stable type, so one status never hides another's
// identity. Duplicates across groups are described once. A response the
// operation already declares at a status keeps its schema and headers and gets
// the merged description. operation is not changed: its maps are copied.
func Problems(operation router.Operation, groups ...[]problem.Details) router.Operation {
	titles := map[int][]string{}
	order := []int{}
	all := slices.Concat(groups...)

	for _, details := range all {
		status := details.Status()

		if status == 0 {
			status = http.StatusInternalServerError
		}

		if _, seen := titles[status]; !seen {
			order = append(order, status)
		}

		title := details.Title() + " (" + details.Type() + ")"

		if !slices.Contains(titles[status], title) {
			titles[status] = append(titles[status], title)
		}
	}

	operation.Responses = maps.Clone(operation.Responses)

	if operation.Responses == nil {
		operation.Responses = map[int]router.Response{}
	}

	for _, status := range order {
		response := operation.Responses[status]
		response.Description = strings.Join(titles[status], "; ")
		operation.Responses[status] = response
	}

	operation.Problems = slices.Concat(operation.Problems, all)

	return operation
}
