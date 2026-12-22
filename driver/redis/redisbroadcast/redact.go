package redisbroadcast

import (
	"fmt"
	"log/slog"
)

// redacted replaces non-empty secrets when a [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings whose Password is replaced by a placeholder
// when it is set.
func (settings Options) redact() plainOptions {
	if settings.Password != "" {
		settings.Password = redacted
	}

	return plainOptions(settings)
}

// String formats settings with Password replaced by "[REDACTED]" when set, so
// %v and %+v never print the secret.
//
// Example:
//
//	record := redisbroadcast.Options{
//		Password: "example",
//	}
//	_ = record.String()
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// It does not change the retained password or shared native TLS settings.
//
// Example:
//
//	record := redisbroadcast.Options{
//		Password: "example",
//	}
//	_ = fmt.Sprintf("%#v", record)
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// It preserves String's password-hiding behavior during structured logging.
//
// Example:
//
//	record := redisbroadcast.Options{
//		Password: "example",
//	}
//	_ = record.LogValue().String()
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
