package oauthauth

import (
	"net/url"

	"arkoren.dev/ark/oauth/oauthauth/internal/provider"
	"arkoren.dev/core/auth"
	"arkoren.dev/core/options"
)

// googleIssuer is the OIDC issuer of Google accounts.
const googleIssuer = "https://accounts.google.com"

// GoogleOptions configures [Google]. Every field is optional. Several literals
// merge in order, later non-zero fields winning (see [options.Merge]), so a field
// cannot be reset to its zero value by a later literal.
//
// Example:
//
//	provider := oauth.Google({
//		HostedDomain: "example.com",
//	})
//	_ = provider
type GoogleOptions struct {
	// HostedDomain restricts logins to one Google Workspace domain. It sends the
	// "hd" authorization parameter, which is only a hint to the account chooser,
	// and rejects every identity whose verified "hd" claim is missing or differs.
	// Empty, the default, permits all domains.
	//
	// Example:
	//
	//	options := oauth.GoogleOptions{
	//		HostedDomain: "example.com",
	//	}
	//	_ = options
	HostedDomain string
}

// Google returns the Google Sign-In provider. It requests the scopes openid,
// email and profile, and reports the issuer "https://accounts.google.com"
// whether the token carries that form or "accounts.google.com".
//
// The External email is set, with EmailVerified true, only when Google reports
// email_verified; otherwise it is empty. Match users on Issuer + Subject, not
// on email. The client is named "google" and supports native ID-token login
// (see [Client.NativeHandler]).
// The layers merge in order (see [GoogleOptions]); the completed restriction is
// captured by value in claim validation.
//
// Example:
//
//	client, err := oauth.New(oauth.Google(), cipher, id, {
//		ClientSecret: secret,
//	})
//	if err != nil {
//		return err
//	}
//	_ = client
func Google(layers ...GoogleOptions) Provider {
	return google(googleIssuer, layers...)
}

// google builds the Google preset with a testable issuer override. It merges
// the layers once and captures the completed settings by value in the claim
// check, which runs later during identity validation.
func google(issuer string, layers ...GoogleOptions) Provider {
	settings := options.Merge(layers)

	// Google also issues tokens with the scheme-less issuer.
	bare := issuer

	if parsed, err := url.Parse(issuer); err == nil {
		bare = parsed.Host
	}

	result := Provider{
		issuer: issuer,
		scopes: []string{"openid", "email", "profile"},
		name:   "google",
		identity: func(external auth.External) (auth.External, error) {
			return provider.Google(external, issuer, bare, settings.HostedDomain)
		},
		// Google returns the nonce an app passes to Credential Manager or
		// Google Sign-In unchanged, in the nonce claim.
		nativeNonce: func(nonce string) string {
			return nonce
		},
	}

	if settings.HostedDomain != "" {
		result.authParams = map[string]string{"hd": settings.HostedDomain}
	}

	return result
}
