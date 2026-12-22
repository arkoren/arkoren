package mqttbroadcast

import (
	"fmt"
	"log/slog"
)

// redacted replaces non-empty secrets when an [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings in which each secret field (Password) that
// is set is replaced by a placeholder. Empty secrets stay empty.
func (settings Options) redact() plainOptions {
	if settings.Password != "" {
		settings.Password = redacted
	}

	return plainOptions(settings)
}

// String formats settings with its secrets replaced by "[REDACTED]" when set,
// so %v and %+v never print Password. Username is not redacted, and direct field
// access is unchanged. This formatting does not sanitize native SDK objects.
//
// Example:
//
//	record := mqttbroadcast.Options{
//		Password: "example",
//	}
//	text := record.String()
//	_ = text // Password appears as [REDACTED].
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v. It redacts nonempty
// Password without mutating the record or hiding Username.
//
// Example:
//
//	record := mqttbroadcast.Options{
//		Password: "example",
//	}
//	text := fmt.Sprintf("%#v", record)
//	_ = text // Password appears as [REDACTED].
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings. It
// retains Username and configuration metadata; direct password access is unsafe.
//
// Example:
//
//	record := mqttbroadcast.Options{
//		Password: "example",
//	}
//	slog.InfoContext(ctx, "MQTT settings", "settings", record)
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
