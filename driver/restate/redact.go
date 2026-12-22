package restate

import (
	"fmt"
	"log/slog"
)

// redacted replaces non-empty secrets when a [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings in which each secret field (AuthKey and AdminAuthKey) that
// is set is replaced by a placeholder. Empty secrets stay empty.
func (settings Options) redact() plainOptions {
	if settings.AuthKey != "" {
		settings.AuthKey = redacted
	}

	if settings.AdminAuthKey != "" {
		settings.AdminAuthKey = redacted
	}

	return plainOptions(settings)
}

// String formats settings with its secrets replaced by "[REDACTED]" when set,
// so %v and %+v never print them.
// Native objects and URL fields retain their existing formatting; avoid putting
// secrets in URLs. It does not mutate the record or its shared dependencies.
//
// Example:
//
//	fmt.Println(Options{
//		AuthKey: "example",
//	}.String())
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// It redacts the same token fields, not arbitrary native object internals.
//
// Example:
//
//	record := Options{
//		AdminAuthKey: "example",
//	}
//	fmt.Printf("%#v\n", record)
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// Log the record, not its raw token fields.
//
// Example:
//
//	record := Options{
//		AuthKey: "example",
//	}
//	slog.InfoContext(ctx, "host settings", "options", record)
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
