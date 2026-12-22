package oauthauth

import (
	"arkoren.dev/core/event"
	"arkoren.dev/core/options"
)

// Options configures [New]. Every field is optional and its zero value selects
// the secure default named on the field; the registered client identifier, the
// cipher and the provider are arguments of [New] instead. When [New] receives
// several literals, each non-zero field of a later one replaces the earlier
// value as a whole (see [options.Merge]), so a field cannot be reset to its zero
// value by a later literal. The two audience lists are the exception described
// on [Options.Audiences] and [Options.NativeAudiences]: an explicitly empty list
// there is stricter than an omitted one and replaces an earlier list.
//
// Options holds the client secret, so formatting it with %v, %+v, %#v or [slog]
// shows "[REDACTED]" for a set secret instead of the value; see [Options.String].
// The published [Client] keeps its own copy of the lists, while the event bus
// stays shared.
//
// Example:
//
//	client, err := oauth.New(oauth.Google(), cipher, "web", {
//		ClientSecret: os.Getenv("OAUTH_CLIENT_SECRET"),
//		RedirectURL:  "https://app.example.com/oauth/callback",
//	})
//	if err != nil {
//		return err
//	}
//	_ = client
type Options struct {
	// ClientSecret is the confidential client secret. Load it through a secret
	// provider rather than committing it to configuration. Empty uses no secret
	// unless a provider derives one, as [Apple] does. It is redacted when the
	// options are formatted.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		ClientSecret: os.Getenv("OAUTH_CLIENT_SECRET"),
	//	}
	//	_ = options.String() // Redacts the secret.
	ClientSecret string

	// RedirectURL is the exact callback URL registered with the provider. It is
	// required by [Client.LoginHandler], which fails without it. Empty is
	// accepted at construction, except for a provider that answers with a form
	// post, which needs an absolute URL with a path.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		RedirectURL: "https://app.example.com/oauth/callback",
	//	}
	//	_ = options
	RedirectURL string

	// Scopes are requested during login. Empty, the default, uses the provider's
	// scopes, and "openid" for plain OIDC providers.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		Scopes: {
	//			"openid",
	//			"email",
	//		},
	//	}
	//	_ = options
	Scopes []string

	// Audiences are the JWT audiences [Client.Verify] accepts. Use API
	// audiences, not the client ID: login callbacks independently accept the
	// client ID for ID tokens, whatever this field says. Nil, the default, and an
	// empty list both make Verify fail with [ErrNoAudiences]. Unlike other lists,
	// the last literal that sets this field wins even when its list is empty, so
	// a later empty list clears an earlier one and never leaves it in force.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		Audiences: {
	//			"https://api.example.com",
	//		},
	//	}
	//	_ = options
	Audiences []string

	// ChallengeURL is the local path [Client.CallbackHandler] redirects to when
	// the login needs a second factor. It must pass
	// [response.ValidateRedirectTarget], or [New] fails. Empty, the default,
	// makes such a callback fail with [ErrNoChallengeURL]. It is not a secret and
	// appears in formatted output.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		ChallengeURL: "/login/challenge",
	//	}
	//	_ = options
	ChallengeURL string

	// Name is the name of this login method, returned by [Client.Name]. An
	// application with several providers mounts each under its name (for example
	// "/auth/{name}"), and it prefixes the login cookie names, so clients of one
	// application need distinct names. Empty, the default, uses the preset's name
	// ("google", "github", "microsoft", "apple") and "oauth" for [OIDC] and
	// [OAuth2] providers. [New] rejects names that produce an invalid HTTP cookie
	// name.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		Name: "corporate",
	//	}
	//	_ = options
	Name string

	// NativeAudiences are the audiences [Client.NativeHandler] accepts in the ID
	// tokens that mobile apps obtain from the provider's own SDK. Nil, the
	// default, and an empty list both make the native handler fail with
	// [ErrNoNativeAudiences]: native tokens are never accepted for an audience the
	// application did not list. As for Audiences, the last literal that sets this
	// field wins even when its list is empty. For Google list the server client
	// ID the apps configure in their SDK (Credential Manager setServerClientId,
	// Google Sign-In serverClientID), which Google documents as the audience of
	// the ID token and which is usually the web client ID given to [New], and any
	// iOS or Android client ID your apps request tokens for; for Apple list the
	// app's bundle ID. Browser callbacks and [Client.Verify] ignore it.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		NativeAudiences: {
	//			"com.example.app",
	//		},
	//	}
	//	_ = options
	NativeAudiences []string

	// AllowInsecure drops the Secure attribute and the "__Host-" cookie prefix so
	// login works over plain HTTP. The default is false, which keeps both. Never
	// enable it in production: it permits login cookies to travel over
	// unencrypted connections.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		AllowInsecure: app.Environment() == application.Development,
	//	}
	//	_ = options
	AllowInsecure bool

	// DisablePKCE stops sending a PKCE challenge with the login. The default,
	// false, sends one. Disable it only for a provider that cannot support PKCE;
	// [Apple] already does without it. A later literal cannot turn PKCE back on.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		DisablePKCE: true,
	//	}
	//	_ = options
	DisablePKCE bool

	// Events receives [LoginSucceeded], [LoginFailed] and [TokenRejected]. Nil,
	// the default, publishes nothing. The bus stays shared; failure payloads
	// contain bounded classifications, not the causes retained by Callback and
	// Verify's returned errors.
	//
	// Example:
	//
	//	options := oauth.Options{
	//		Events: bus,
	//	}
	//	_ = options
	Events *event.Bus
}

// mergeOptions merges layers and keeps the audience lists apart from their
// omission: for each of the two lists, the last layer with a non-nil list wins
// even when that list is empty, because an empty list accepts no audience and
// is stricter than the earlier list it replaces. Every other field follows
// [options.Merge]. The result owns copies of its lists.
func mergeOptions(layers []Options) Options {
	settings := options.Merge(layers)

	for _, layer := range layers {
		if layer.Audiences != nil {
			settings.Audiences = append([]string{}, layer.Audiences...)
		}

		if layer.NativeAudiences != nil {
			settings.NativeAudiences = append([]string{}, layer.NativeAudiences...)
		}
	}

	return settings
}
