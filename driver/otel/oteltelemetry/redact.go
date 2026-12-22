package oteltelemetry

import (
	"fmt"
	"log/slog"
	"maps"
)

// redacted replaces every exporter header value when an [Options] record is
// formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings whose header values, which commonly carry
// an API key, are replaced by a placeholder. Header names stay visible and the
// original map is untouched.
func (settings Options) redact() plainOptions {
	if len(settings.Headers) > 0 {
		headers := maps.Clone(settings.Headers)

		for name := range headers {
			headers[name] = redacted
		}

		settings.Headers = headers
	}

	return plainOptions(settings)
}

// String formats settings with every header value replaced by "[REDACTED]", so
// %v and %+v never print an exporter credential. Other fields, including the
// endpoint, remain visible.
//
// Example:
//
//	record := oteltelemetry.Options{
//		Headers: map[string]string{
//			"Authorization": "Bearer example",
//		},
//	}
//	_ = record.String()
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v. It changes only
// formatting, not the retained headers or native providers.
//
// Example:
//
//	record := oteltelemetry.Options{
//		Headers: map[string]string{
//			"Authorization": "Bearer example",
//		},
//	}
//	_ = fmt.Sprintf("%#v", record)
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings, with
// the same header hiding as String.
//
// Example:
//
//	record := oteltelemetry.Options{
//		Headers: map[string]string{
//			"Authorization": "Bearer example",
//		},
//	}
//	_ = record.LogValue().String()
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}

// Format replaces fmt's value output with a fixed driver type label, ignoring
// the verb and flags passed to it. Reflection into a Driver would bypass the
// formatting methods of [Options] and expose its header values. The fmt package
// still handles type (%T) and pointer (%p) verbs itself.
//
// Example:
//
//	driver := oteltelemetry.New()
//	text := fmt.Sprintf("%+v", driver) // "oteltelemetry.Driver"
//	_ = text
func (driver *Driver) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprint(state, "oteltelemetry.Driver") // fmt.Formatter cannot return writer errors.
}
