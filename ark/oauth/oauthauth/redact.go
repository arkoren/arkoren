package oauthauth

import (
	"fmt"
	"log/slog"
)

// redacted replaces a non-empty secret when [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings in which the secret field (ClientSecret),
// when set, is replaced by a placeholder. An empty secret stays empty.
func (settings Options) redact() plainOptions {
	if settings.ClientSecret != "" {
		settings.ClientSecret = redacted
	}

	return plainOptions(settings)
}

// String formats the options with the client secret replaced by "[REDACTED]"
// when set, so %v and %+v never print it.
//
// Example:
//
//	settings := oauth.Options{
//		ClientSecret: "secret",
//	}
//	text := settings.String()
//	_ = text // contains [REDACTED]
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats the options like [Options.String] for %#v. An empty secret
// remains empty; formatting does not mutate the options.
//
// Example:
//
//	settings := oauth.Options{
//		ClientSecret: "secret",
//	}
//	text := settings.GoString()
//	_ = text // contains [REDACTED]
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of the options.
// Use it for diagnostics without logging the confidential client secret.
//
// Example:
//
//	settings := oauth.Options{
//		ClientSecret: "secret",
//	}
//	value := settings.LogValue()
//	_ = value.String() // contains [REDACTED]
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
