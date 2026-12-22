package apitoken

import (
	"net/http"

	"arkoren.dev/core/auth"
	"arkoren.dev/core/http/router"
	"arkoren.dev/foundation/problem"
	"arkoren.dev/foundation/validate"

	"arkoren.dev/ark/iam/internal/web"
)

// deviceBody is the JSON body of [Issuer.ExchangeHandler].
type deviceBody struct {
	Device string `json:"device"`
}

// requestSchema parses the body of [Issuer.CreateHandler]. It fixes the member
// types and documents them; the name, the scope catalog and the expiry are
// checked by [Issuer.Issue], which answers the stable [ErrInvalidRequest].
var requestSchema = validate.Struct[Request]({
	"Name":      validate.String().Describe("Labels the token in the user's list. Required, at most 255 bytes."),
	"Scopes":    validate.Slice[string]().Describe("The scopes to grant: a subset of the scope catalog that the user may hold. Empty grants none."),
	"ExpiresAt": validate.Time().Describe("Optionally ends the token. It must be in the future and within the maximum lifetime when one is set; omitted means no expiry, or the maximum lifetime when set."),
})

// deviceSchema parses the body of [Issuer.ExchangeHandler]; the device name is
// checked by [Issuer.IssueDevice].
var deviceSchema = validate.Struct[deviceBody]({
	"Device": validate.String().Describe("The device's name, which labels the token. Required, at most 255 bytes."),
})

// idParameter describes the {id} path parameter of a token.
const idParameter = `{"type":"string","description":"The token's ID, as listed by the tokens route."}`

// ListOperation describes [Issuer.ListHandler]. It needs a browser session (a
// token cannot list tokens) and answers 200 with the user's tokens, newest
// first.
//
// Example:
//
//	web.Get("/tokens", issuer.ListHandler(), apitoken.ListOperation)
var ListOperation = web.Problems({
	Summary: "List API tokens",
	Description: "Lists the logged-in user's tokens, newest first, without their secrets. " +
		"Needs a browser session: a token cannot list tokens.",
	Tags: {
		"tokens",
	},
	Responses: {
		http.StatusOK: {
			Description: "The user's tokens",
			Schema:      validate.Infer[[]Token](),
		},
	},
}, web.SessionProblems)

// CreateOperation describes [Issuer.CreateHandler]. It needs a browser session
// and a fresh login and answers 201 with the token and its secret, which is
// shown once. An invalid request is 422 [ErrInvalidRequest] and a scope the
// user may not hold 403 [ErrScopeNotGranted]; an unverified email is 403.
//
// Example:
//
//	web.Post("/tokens", issuer.CreateHandler(guard), apitoken.CreateOperation)
var CreateOperation = web.Problems({
	Summary: "Create a personal API token",
	Description: "Creates a named, scoped token for the logged-in user. The secret is shown once, in the " +
		"response. Needs a browser session and a fresh login, so a hijacked old session cannot mint a long-lived credential.",
	Tags: {
		"tokens",
	},
	Body: {
		Schema: requestSchema,
	},
	Responses: {
		http.StatusCreated: {
			Description: "Token created; the secret is shown once",
			Schema:      validate.Infer[secretBody](),
		},
	},
}, web.BodyProblems, web.FreshProblems, web.VerifiedProblems, []problem.Details{ErrInvalidRequest, ErrScopeNotGranted})

// DeleteOperation describes [Issuer.DeleteHandler]. It needs a browser session
// and answers 204 when the user's token was revoked, or 404 [ErrNotFound] when
// it does not exist or belongs to someone else.
//
// Example:
//
//	web.Delete("/tokens/{id}", issuer.DeleteHandler(), apitoken.DeleteOperation)
var DeleteOperation = web.Problems({
	Summary: "Revoke an API token",
	Description: "Revokes one of the logged-in user's tokens. A token that does not exist, or belongs to " +
		"someone else, is not found. Needs a browser session.",
	Tags: {
		"tokens",
	},
	Parameters: {
		{
			Name:   "id",
			In:     "path",
			Schema: router.RawSchema(idParameter),
		},
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Token revoked",
		},
	},
}, web.SessionProblems, []problem.Details{ErrNotFound})

// ExchangeOperation describes [Issuer.ExchangeHandler]. It trades a browser
// login at most [ExchangeWindow] old for a device token (201 with the token and
// its secret) and ends that login, so the response clears the session cookie. A
// stale session is 403 and an unverified email 403.
//
// Example:
//
//	web.Post("/device-tokens", issuer.ExchangeHandler(guard), apitoken.ExchangeOperation)
var ExchangeOperation = web.Problems({
	Summary: "Exchange a login for a device token",
	Description: "Trades the browser-session login for a device token and ends that login: the device keeps " +
		"the token and no cookie. Needs a browser session whose login is at most five minutes old; a device logs in " +
		"through the ordinary routes and exchanges right away. The token carries the scopes the user may hold now. " +
		"The secret is shown once.",
	Tags: {
		"tokens",
	},
	Body: {
		Schema: deviceSchema,
	},
	Responses: {
		http.StatusCreated: {
			Description: "Device token issued; the secret is shown once",
			Schema:      validate.Infer[secretBody](),
			Headers: {
				"Set-Cookie": web.SetCookie,
			},
		},
	},
}, web.BodyProblems, web.SessionProblems, web.VerifiedProblems, []problem.Details{auth.ErrNoStepUpMethod, ErrInvalidRequest})

// DeleteCurrentOperation describes [Issuer.DeleteCurrentHandler], a device's
// logout. It needs a bearer token of the issuer, not a browser session, and
// answers 204 after revoking the presented token; any other credential is 401.
//
// Example:
//
//	api.Delete("/device-tokens/current", issuer.DeleteCurrentHandler(), apitoken.DeleteCurrentOperation)
var DeleteCurrentOperation = web.Problems({
	Summary: "Revoke the presented device token",
	Description: "Revokes the token the request presented, which is how a device logs out. " +
		"Accepts any token of this issuer as a bearer credential; a browser session or another credential is unauthenticated.",
	Tags: {
		"tokens",
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Token revoked",
		},
	},
}, web.SessionProblems)
