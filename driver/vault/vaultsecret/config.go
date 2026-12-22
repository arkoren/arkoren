package vaultsecret

import (
	"log/slog"

	"github.com/hashicorp/vault/api"
)

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When New receives several literals, each
// non-zero field of a later one replaces the earlier value (see [options.Merge]).
// [NewFrom] takes no options: the supplied client carries its own settings.
// String, GoString and LogValue redact a nonempty Token, so logging an Options
// value never prints the static token. Other fields retain their existing
// formatting, so do not put secrets in Address or in an auth method's formatter;
// native Auth methods and the Logger remain shared, caller-owned handles.
//
// Example:
//
//	driver, err := vaultsecret.New({
//		Address: "https://vault.internal:8200",
//		Token:   os.Getenv("VAULT_TOKEN"),
//	})
//	if err != nil {
//		return err
//	}
//	_ = driver
type Options struct {
	// Address overrides the Vault server address when non-empty. Empty, the
	// default, follows the SDK environment (VAULT_ADDR) and default chain. It does
	// not connect to Vault. The text is not redacted when formatted.
	//
	// Example:
	//
	//	record := vaultsecret.Options{
	//		Address: "https://vault.internal:8200",
	//	}
	//	_ = record.Address
	Address string

	// Token authenticates requests with a static token when non-empty. Empty,
	// the default, retains the SDK token (VAULT_TOKEN). The driver never renews
	// a static token; prefer Auth for renewable login credentials. Formatting
	// masks this field; reading it returns the secret.
	//
	// Example:
	//
	//	record := vaultsecret.Options{
	//		Token: token,
	//	}
	//	_ = record.String() // Contains [REDACTED], not the token.
	Token string

	// Mount selects the KV v2 mount. Empty, the default, selects "secret"; no
	// mount is created.
	//
	// Example:
	//
	//	record := vaultsecret.Options{
	//		Mount: "application",
	//	}
	//	_ = record.Mount
	Mount string

	// Auth logs in with a Vault auth method instead of a static Token, for
	// example approle.NewAppRoleAuth or kubernetes.NewKubernetesAuth from
	// github.com/hashicorp/vault/api/auth. [New] retains it without invoking
	// it. [Driver.Start] logs in and, when the login token is renewable, keeps
	// it renewed until [Driver.Stop]; when renewal ends (maximum TTL reached or
	// renewal failed) the driver logs in again. Nil, the default, disables
	// managed authentication. The method and its formatter remain shared, not
	// recursively sanitized.
	//
	// Example:
	//
	//	record := vaultsecret.Options{
	//		Auth: loginMethod,
	//	}
	//	_ = record.Auth
	Auth api.AuthMethod

	// Logger receives renewal and re-login stages and retry delays, not native
	// error text, credentials or response bodies. Nil, the default, selects
	// [slog.Default] when a managed-authentication driver is constructed.
	//
	// Example:
	//
	//	record := vaultsecret.Options{
	//		Logger: slog.New(slog.NewJSONHandler(output, nil)),
	//	}
	//	_ = record.Logger
	Logger *slog.Logger
}
