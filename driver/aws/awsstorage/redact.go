package awsstorage

import (
	"fmt"
	"log/slog"
)

// redactedOptions mirrors [Options] for formatting, with Credentials reduced
// to its type: a static provider would otherwise print its secret key.
type redactedOptions struct {
	// Region preserves the configured AWS region in diagnostic output.
	Region string

	// Endpoint preserves the configured service endpoint for diagnostics.
	Endpoint string

	// Prefix preserves the object-key namespace without exposing credentials.
	Prefix string

	// Credentials contains only the provider type marker, never its secrets.
	Credentials string
}

// redact returns settings with Credentials replaced by "[REDACTED <type>]" when
// set. The provider is only inspected for its type: it is never retrieved or
// formatted.
func (settings Options) redact() redactedOptions {
	credentials := ""

	if settings.Credentials != nil {
		credentials = fmt.Sprintf("[REDACTED %T]", settings.Credentials)
	}

	return redactedOptions{
		Region:      settings.Region,
		Endpoint:    settings.Endpoint,
		Prefix:      settings.Prefix,
		Credentials: credentials,
	}
}

// String formats settings with its credentials redacted, so %v and %+v never
// print credential-provider contents. Endpoint and Prefix are not sanitized.
//
// Example:
//
//	record := awsstorage.Options{
//		Region:      "eu-west-1",
//		Credentials: provider,
//	}
//	diagnostic := record.String()
//	_ = diagnostic
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// Native provider objects remain shared but only their type enters the result.
//
// Example:
//
//	diagnostic := fmt.Sprintf("%#v", awsstorage.Options{
//		Credentials: provider,
//	})
//	_ = diagnostic
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// It does not retrieve credentials or invoke native provider formatters.
//
// Example:
//
//	slog.Info("storage options", "options", awsstorage.Options{
//		Credentials: provider,
//	})
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
