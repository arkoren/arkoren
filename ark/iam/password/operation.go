package password

import (
	"net/http"

	"arkoren.dev/core/auth"
	"arkoren.dev/foundation/problem"
	"arkoren.dev/foundation/validate"

	"arkoren.dev/ark/iam/internal/web"
)

// credentialsBody is the JSON body of [Verifier.LoginHandler] and
// [Verifier.RegisterHandler]. The identifier is "email" in the usual case;
// "identifier" is accepted for applications whose users log in with something
// else.
type credentialsBody struct {
	Email      string `json:"email"`
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

// changeBody is the JSON body of [Verifier.ChangeHandler].
type changeBody struct {
	Current  string `json:"current_password"`
	Password string `json:"password"`
}

// forgotBody is the JSON body of [Verifier.ForgotHandler].
type forgotBody struct {
	Email      string `json:"email"`
	Identifier string `json:"identifier"`
}

// resetBody is the JSON body of [Verifier.ResetHandler].
type resetBody struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// credentialsSchema parses the login and registration bodies. It only fixes the
// member types and documents them: whether the identifier and password are
// present is the handler's own answer, [ErrInvalidCredentials], which must stay
// the same for every cause.
var credentialsSchema = validate.Struct[credentialsBody]({
	"Email":      validate.String().Describe("The user's email address. Send either email or identifier."),
	"Identifier": validate.String().Describe("The login identifier for applications whose users log in with something other than an email. Used when email is empty."),
	"Password":   validate.String().Describe("The password. Required."),
})

// changeSchema parses the password change body. Presence and policy are checked
// by the handler, which returns the stable problems of this package.
var changeSchema = validate.Struct[changeBody]({
	"Current":  validate.String().Describe("The current password. Required unless the user has no password yet."),
	"Password": validate.String().Describe("The new password. Required; it must satisfy the password policy."),
})

// forgotSchema parses the forgot-password body.
var forgotSchema = validate.Struct[forgotBody]({
	"Email":      validate.String().Describe("The email address of the account, exactly as typed. Send either email or identifier."),
	"Identifier": validate.String().Describe("The login identifier, exactly as typed. Used when email is empty."),
})

// resetSchema parses the reset-password body.
var resetSchema = validate.Struct[resetBody]({
	"Token":    validate.String().Describe("The signed reset link value from the reset email. Required."),
	"Password": validate.String().Describe("The new password. Required; it must satisfy the password policy."),
})

// LoginOperation describes [Verifier.LoginHandler]. The body takes email (or
// identifier) and password, and a failure is the same 422
// [ErrInvalidCredentials] for every cause. A complete login is 204; a user with
// a second factor is parked and answered 202 with the methods to use at the
// challenge route. Both set the session cookie. Failed attempts are throttled
// (429 with Retry-After). The annotation changes no handler behavior.
//
// Example:
//
//	web.Post("/login", verifier.LoginHandler(guard), password.LoginOperation)
var LoginOperation = web.Problems({
	Summary: "Log in with a password",
	Description: "Authenticates the user and starts a session. Answers 204 when the login is complete, " +
		"or 202 with the second-factor methods the client can use when the user has to answer a challenge. " +
		"Every failure answers the same 422 problem, so the response never says whether the identifier exists. " +
		"Failed attempts count against limits per identifier and client address, per identifier, and per client address.",
	Tags: {
		"authentication",
	},
	Body: {
		Schema: credentialsSchema,
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Logged in",
			Headers: {
				"Set-Cookie": web.SetCookie,
			},
		},
		http.StatusAccepted: {
			Description: "A second factor is required",
			Schema:      validate.Infer[auth.SecondFactorChallenge](),
			Headers: {
				"Set-Cookie": web.SetCookie,
			},
		},
		http.StatusTooManyRequests: {
			Headers: {
				"Retry-After": web.RetryAfter,
			},
		},
	},
}, web.BodyProblems, []problem.Details{ErrInvalidCredentials, ErrThrottled})

// RegisterOperation describes [Verifier.RegisterHandler]. It always answers 202
// with no body and never logs the user in, so the answer does not say whether the
// identifier was free. Registrations are throttled (429 with Retry-After), and a
// password that fails the policy is 422 [ErrInvalidPassword].
//
// Example:
//
//	web.Post("/register", verifier.RegisterHandler(), password.RegisterOperation)
var RegisterOperation = web.Problems({
	Summary: "Register a user",
	Description: "Creates a user with a password. Always answers 202 with no body and never logs the user in, " +
		"so the answer does not reveal whether the identifier was free: the owner of a taken identifier is notified instead. " +
		"A new user is unverified until the email is verified. Registrations are throttled per identifier and per client address.",
	Tags: {
		"authentication",
	},
	Body: {
		Schema: credentialsSchema,
	},
	Responses: {
		http.StatusAccepted: {
			Description: "Registration accepted",
		},
		http.StatusTooManyRequests: {
			Headers: {
				"Retry-After": web.RetryAfter,
			},
		},
	},
}, web.BodyProblems, []problem.Details{ErrInvalidPassword, ErrThrottled})

// ChangeOperation describes [Verifier.ChangeHandler]. It needs a browser session
// and a fresh login, answers 204 and re-issues the session cookie because the
// other logins of the user end. A wrong current password is 422
// [ErrInvalidCredentials], a password that fails the policy 422
// [ErrInvalidPassword] and too many attempts 429 [ErrThrottled].
//
// Example:
//
//	web.Put("/password", verifier.ChangeHandler(guard), password.ChangeOperation)
var ChangeOperation = web.Problems({
	Summary: "Change the password",
	Description: "Sets a new password for the logged-in user. Needs a browser session and a fresh login; " +
		"current_password is required unless the user has no password yet. Ends the user's other logins and keeps this one. " +
		"Reset links sent before stop working. A failing change hook answers 500 after the password has changed; repeat the request.",
	Tags: {
		"authentication",
	},
	Body: {
		Schema: changeSchema,
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Password changed",
			Headers: {
				"Set-Cookie": web.SetCookie,
			},
		},
		http.StatusTooManyRequests: {
			Headers: {
				"Retry-After": web.RetryAfter,
			},
		},
	},
}, web.BodyProblems, web.FreshProblems, []problem.Details{ErrInvalidPassword, ErrInvalidCredentials, ErrThrottled, problem.InternalServerError()})

// ForgotOperation describes [Verifier.ForgotHandler]. It answers an empty 202
// whether or not the user exists, because the work is stored for a worker, and
// throttles requests per identifier as typed and per client address (429 with
// Retry-After).
//
// Example:
//
//	web.Post("/password/forgot", verifier.ForgotHandler(), password.ForgotOperation)
var ForgotOperation = web.Problems({
	Summary: "Request a password reset",
	Description: "Stores a request to email a reset link and answers an empty 202 whether or not the user exists. " +
		"The lookup, the signing and the email happen in the worker, and the email goes to the address stored with the user. " +
		"A dispatch failure answers 500 because the work was not stored; the client should try again.",
	Tags: {
		"authentication",
	},
	Body: {
		Schema: forgotSchema,
	},
	Responses: {
		http.StatusAccepted: {
			Description: "Request accepted",
		},
		http.StatusTooManyRequests: {
			Headers: {
				"Retry-After": web.RetryAfter,
			},
		},
	},
}, web.BodyProblems, []problem.Details{ErrThrottled, problem.InternalServerError()})

// ResetOperation describes [Verifier.ResetHandler]. It answers 204, never logs
// the user in, and ends all the user's logins. An invalid, expired or used link
// is 422 [ErrInvalidToken] and a password that fails the policy 422
// [ErrInvalidPassword].
//
// Example:
//
//	web.Post("/password/reset", verifier.ResetHandler(guard), password.ResetOperation)
var ResetOperation = web.Problems({
	Summary: "Reset the password",
	Description: "Sets a new password from the signed link of a reset email. The link is single use and dies " +
		"with any change of the password. The user's sessions, pending logins and API tokens end, and the user is not " +
		"logged in: they log in again afterwards, with their second factor if they have one.",
	Tags: {
		"authentication",
	},
	Body: {
		Schema: resetSchema,
	},
	Responses: {
		http.StatusNoContent: {
			Description: "Password reset",
		},
	},
}, web.BodyProblems, []problem.Details{ErrInvalidToken, ErrInvalidPassword})
