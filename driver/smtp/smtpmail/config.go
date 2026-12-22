package smtpmail

import (
	"errors"
	"time"
)

// TLSMode determines how [Driver] secures an SMTP connection. String values
// are suitable for configuration and JSON; empty selects [TLSModeStartTLS].
//
// Example:
//
//	mode := smtpmail.TLSMode("implicit")
//	_ = mode == smtpmail.TLSModeImplicit
type TLSMode string

const (
	// TLSModeStartTLS requires the server to upgrade the connection with
	// STARTTLS. It is the default, including when the configured mode is empty.
	//
	// Example:
	//
	//	mode := smtpmail.TLSModeStartTLS
	//	_ = string(mode) // "starttls"
	TLSModeStartTLS TLSMode = "starttls"

	// TLSModeImplicit starts the connection with TLS before SMTP negotiation.
	//
	// Example:
	//
	//	mode := smtpmail.TLSModeImplicit
	//	_ = string(mode) // "implicit"
	TLSModeImplicit TLSMode = "implicit"

	// TLSModeNone sends SMTP commands without transport encryption.
	//
	// It is an explicit opt-in for unauthenticated trusted-local delivery,
	// such as a Mailpit development server.
	//
	// Example:
	//
	//	mode := smtpmail.TLSModeNone
	//	_ = string(mode) // "none"
	TLSModeNone TLSMode = "none"
)

// DefaultTimeout bounds an SMTP exchange when the configured Timeout is zero.
// Zero selects this default; exactly -1 disables the driver's limit, but
// context cancellation and any context deadline still apply.
//
// Example:
//
//	driver, err := smtpmail.New("smtp.example.com", 587, {
//		Timeout: smtpmail.DefaultTimeout,
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = mail.New(driver)
const DefaultTimeout = 30 * time.Second

// Options configures [New]. Every field is optional and its zero value selects
// the default documented on the field. When [New] receives several literals,
// each non-zero field of a later one replaces the earlier value (see
// [options.Merge]). The record holds a password: its String, GoString and
// LogValue methods and fmt verbs dispatched to them print "[REDACTED]" in its
// place, while the field keeps the raw value. Reading the field or converting
// the record to a method-free type does not redact. Prefer loading the password
// from the environment or a secret manager.
//
// Example:
//
//	driver, err := smtpmail.New("smtp.example.com", 587, {
//		Username: "user",
//		Password: os.Getenv("SMTP_PASSWORD"),
//	})
//	if err != nil {
//		panic(err)
//	}
//	_ = driver
type Options struct {
	// Username is the optional SMTP authentication username. It requires
	// encrypted transport and a Password. The default, empty with an empty
	// Password, means no authentication.
	//
	// Example:
	//
	//	options := smtpmail.Options{
	//		Username: "smtp-user",
	//	}
	//	_ = options
	Username string

	// Password is the optional SMTP authentication password. It requires
	// encrypted transport and a Username. The default, empty with an empty
	// Username, means no authentication. New rejects exactly one of the two.
	//
	// Example:
	//
	//	options := smtpmail.Options{
	//		Password: "secret",
	//	}
	//	_ = options.String() // Redacted.
	Password string

	// TLSMode determines the required transport encryption mode. The default,
	// empty, is [TLSModeStartTLS]; plaintext needs an explicit [TLSModeNone],
	// which permits only unauthenticated trusted-local delivery. New rejects
	// unknown modes and credentials with [TLSModeNone].
	//
	// Example:
	//
	//	options := smtpmail.Options{
	//		TLSMode: smtpmail.TLSModeStartTLS,
	//	}
	//	_ = options
	TLSMode TLSMode

	// Timeout bounds dialing and the whole SMTP exchange when the context has no
	// earlier deadline. Zero uses [DefaultTimeout]; exactly -1 disables the
	// limit; any other negative value keeps the default, so a miscalculated
	// duration never removes the bound.
	//
	// Example:
	//
	//	options := smtpmail.Options{
	//		Timeout: 10 * time.Second,
	//	}
	//	_ = options
	Timeout time.Duration
}

// validateConnectionConfig verifies the SMTP connection settings.
func validateConnectionConfig(host string, port uint16, settings Options) error {
	if host == "" {
		return errors.New("smtp host is required")
	}

	if port == 0 {
		return errors.New("smtp port is required")
	}

	switch settings.TLSMode {
	case TLSModeStartTLS, TLSModeImplicit, TLSModeNone:
	default:
		return errors.New("smtp tls mode is invalid")
	}

	return nil
}

// validateCredentials verifies SMTP authentication settings are complete and secure.
func validateCredentials(settings Options) error {
	if (settings.Username == "") != (settings.Password == "") {
		return errors.New("smtp username and password must both be set")
	}

	if settings.Username != "" && settings.TLSMode == TLSModeNone {
		return errors.New("smtp authentication requires encrypted transport")
	}

	return nil
}
