package oauthauth

import (
	"maps"
	"net/http"
	"slices"
	"strings"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/request"
	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/problem"
	"arkoren.dev/foundation/validate"
)

// nativeLoginSchema parses the body of [Client.NativeHandler]. It fixes the
// member type and documents it; a missing token is the handler's own
// [ErrInvalidLoginRequest].
var nativeLoginSchema = validate.Struct[nativeLoginBody]({
	"IDToken": validate.String().Describe("The ID token the provider's mobile SDK issued to the app. Required."),
})

// sessionCookieSchema describes the Set-Cookie header the session middleware
// adds when a login changes the session.
const sessionCookieSchema = `{"type":"string","description":"The session cookie. Its name and attributes belong to the session middleware."}`

// locationSchema describes the Location header of a redirect.
const locationSchema = `{"type":"string"}`

// withProblems declares the problems of operation. The described problems also
// give the response of their status a description: problems that share a
// status are described together, so one status never hides another's identity,
// and the description lists each title with its stable type. The plain
// problems are declared after them and keep the description of their status
// derived from their own title. A description that operation already sets for a
// status is replaced by the problem description, and operation is not modified.
func withProblems(operation router.Operation, described []problem.Details, plain ...problem.Details) router.Operation {
	titles := map[int][]string{}
	order := []int{}

	for _, details := range described {
		status := details.Status()

		if _, seen := titles[status]; !seen {
			order = append(order, status)
		}

		title := details.Title() + " (" + details.Type() + ")"

		if !slices.Contains(titles[status], title) {
			titles[status] = append(titles[status], title)
		}
	}

	responses := maps.Clone(operation.Responses)

	if responses == nil {
		responses = map[int]router.Response{}
	}

	for _, status := range order {
		response := responses[status]
		response.Description = strings.Join(titles[status], "; ")
		responses[status] = response
	}

	operation.Responses = responses
	operation.Problems = slices.Concat(described, plain)

	return operation
}

// LoginOperation describes [Client.LoginHandler]. It needs no identity,
// remembers the optional return_to target in a sealed cookie and redirects (302)
// to the provider; fresh=1 asks an OpenID Connect provider to authenticate the
// user again. An unsafe return_to is 400 [ErrInvalidLoginRequest], a client that
// has not started 503 [ErrNotStarted], and an unreachable provider 502
// [ErrProviderUnavailable]. The annotation changes no handler behavior.
//
// Example:
//
//	web.Get("/auth/google", client.LoginHandler(), oauthauth.LoginOperation)
var LoginOperation = withProblems(router.Operation{
	Summary: "Start a login",
	Description: "Redirects the browser to the identity provider to start an Authorization Code login. " +
		"The login state (state, nonce and PKCE verifier) travels in a sealed cookie that lives a few minutes. " +
		"It needs no session.",
	Tags: {
		"oauth",
	},
	Parameters: {
		{
			Name:   "return_to",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string","default":"/","description":"A local path to return to after the login. Unsafe or non-local targets are rejected."}`),
		},
		{
			Name:   "fresh",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string","enum":["1"],"description":"Asks an OpenID Connect provider to authenticate the user again (prompt=login, max_age=0). A hint that providers may ignore; OAuth2 providers ignore it."}`),
		},
	},
	Responses: {
		http.StatusFound: {
			Description: "Redirected to the provider",
			Headers: {
				"Location":   router.RawSchema(locationSchema),
				"Set-Cookie": router.RawSchema(`{"type":"string","description":"The sealed login state cookie."}`),
			},
		},
	},
}, []problem.Details{
	ErrInvalidLoginRequest,
	ErrProviderUnavailable,
	ErrNotStarted,
})

// CallbackOperation describes [Client.CallbackHandler], registered for GET and,
// for providers that answer with a form post (Apple), POST, on one path: it
// carries no operation ID. The provider's code, state and error arrive as query
// parameters (GET) or form fields (POST). A verified login that is complete
// redirects (302) to the saved return target, one that needs a second factor to
// [Options.ChallengeURL]. A callback that cannot be verified is 400
// [ErrInvalidCallback], a session-less request 401, and an identity the
// application's resolver refuses is the resolver's problem, such as a 403.
//
// Example:
//
//	web.Methods([]string{http.MethodGet, http.MethodPost}, "/auth/google/callback",
//		client.CallbackHandler(guard, resolve), oauthauth.CallbackOperation)
var CallbackOperation = withProblems(router.Operation{
	Summary: "Finish a login",
	Description: "Receives the provider's redirect, verifies the sealed login state, exchanges the code, verifies " +
		"the identity, maps it to a local user with the application's resolver and begins the login on the guard. " +
		"The parameters arrive as query parameters on GET and as form fields on POST (providers that answer with a form post). " +
		"A complete login redirects to the return target saved at the start; a login that needs a second factor redirects to " +
		"the configured challenge URL. The login cookie is consumed and a replayed callback fails. " +
		"It needs the session cookie of the browser that started the login.",
	Tags: {
		"oauth",
	},
	Parameters: {
		{
			Name:   "code",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string","description":"The authorization code. Form field on POST."}`),
		},
		{
			Name:   "state",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string","description":"The state of the login that started. Form field on POST."}`),
		},
		{
			Name:   "error",
			In:     "query",
			Schema: router.RawSchema(`{"type":"string","description":"The provider's error code when access was denied. Form field on POST."}`),
		},
	},
	Responses: {
		http.StatusFound: {
			Description: "Logged in or parked for a second factor; redirected",
			Headers: {
				"Location":   router.RawSchema(locationSchema),
				"Set-Cookie": router.RawSchema(sessionCookieSchema),
			},
		},
	},
}, []problem.Details{
	ErrInvalidCallback,
	auth.ErrUnauthenticated,
	ErrProviderUnavailable,
	ErrNotStarted,
})

// NonceOperation describes [Client.NonceHandler]. It needs the session cookie and
// answers 200 with the nonce the mobile app includes in its ID token request,
// stored in the session for one native login; the answer is not cacheable. A
// provider without native login is 501 [ErrUnsupported].
//
// Example:
//
//	web.Get("/auth/google/nonce", client.NonceHandler(), oauthauth.NonceOperation)
var NonceOperation = withProblems(router.Operation{
	Summary: "Native login nonce",
	Description: "Issues a random nonce and stores it in the session. The mobile app puts it in its ID token " +
		"request to the provider's SDK, and the native login route checks the token carries it. The nonce is single use and " +
		"lives a few minutes. Needs a session; the answer is not cacheable.",
	Tags: {
		"oauth",
	},
	Responses: {
		http.StatusOK: {
			Description: "The nonce",
			Schema:      router.RawSchema(`{"type":"object","required":["nonce"],"properties":{"nonce":{"type":"string"}}}`),
			Headers: {
				"Cache-Control": router.RawSchema(`{"type":"string","const":"no-store"}`),
			},
		},
	},
}, []problem.Details{
	auth.ErrUnauthenticated,
	ErrUnsupported,
})

// NativeOperation describes [Client.NativeHandler]. The body carries the app's ID
// token, which is verified with its nonce and audience; a complete login is 204
// and a parked one 202 with the second-factor methods, both with the session
// cookie. A missing token is 400 [ErrInvalidLoginRequest], a token that fails
// verification or carries the wrong nonce 400 [ErrInvalidCallback], malformed
// JSON 400, a body of the wrong shape 422, no session 401 and an unsupported
// provider 501 [ErrUnsupported].
//
// Example:
//
//	web.Post("/auth/google/native", client.NativeHandler(guard, resolve), oauthauth.NativeOperation)
var NativeOperation = withProblems(router.Operation{
	Summary: "Native login",
	Description: "Logs a user in with an ID token the provider's mobile SDK issued to the app. The token must " +
		"carry the nonce issued by the nonce route for this session and an accepted native audience. " +
		"Answers 204 when the login is complete, or 202 with the second-factor methods when the user has to answer a challenge. " +
		"Needs the session cookie of the nonce request.",
	Tags: {
		"oauth",
	},
	Body: {
		Schema: nativeLoginSchema,
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Logged in",
			Headers: {
				"Set-Cookie": router.RawSchema(sessionCookieSchema),
			},
		},
		http.StatusAccepted: {
			Description: "A second factor is required",
			Schema:      validate.Infer[auth.SecondFactorChallenge](),
			Headers: {
				"Set-Cookie": router.RawSchema(sessionCookieSchema),
			},
		},
	},
}, []problem.Details{
	ErrInvalidLoginRequest,
	ErrInvalidCallback,
	request.ErrInvalidJSON,
	request.ErrValidationFailed,
	auth.ErrUnauthenticated,
	ErrUnsupported,
	ErrProviderUnavailable,
	ErrNotStarted,
}, request.ErrBodyTooLarge)
