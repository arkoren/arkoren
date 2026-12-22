package smtpmail

import (
	"fmt"
	"log/slog"
)

// redacted replaces non-empty secrets when an [Options] record is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// Format replaces fmt's value output with a fixed driver type label, ignoring
// the verb and flags passed to it. Reflection into a Driver would bypass Options'
// formatting methods and expose its password. The value receiver protects both
// driver pointers and copied driver values.
// The formatter has no error return, so errors from the fmt-owned writer cannot
// be propagated. It never formats credentials, hostnames, or configuration.
// The fmt package still handles type (%T) and pointer (%p) verbs itself.
//
// Example:
//
//	driver, err := smtpmail.New("smtp.example.com", 587)
//	if err != nil {
//		panic(err)
//	}
//	text := fmt.Sprintf("%+v", driver) // "smtpmail.Driver"
//	_ = text
func (driver Driver) Format(state fmt.State, _ rune) {
	_, _ = fmt.Fprint(state, "smtpmail.Driver") // fmt.Formatter cannot return writer errors.
}

// redact returns a copy of options in which each secret field (Password) that
// is set is replaced by a placeholder. Empty secrets stay empty.
func (options Options) redact() plainOptions {
	if options.Password != "" {
		options.Password = redacted
	}

	return plainOptions(options)
}

// String formats options with its password replaced by "[REDACTED]" when set,
// so %v and %+v never print it. An empty password stays empty; other fields,
// including Username, remain visible and may contain personal information.
//
// Example:
//
//	options := smtpmail.Options{
//		Password: "secret",
//	}
//	text := options.String()
//	_ = strings.Contains(text, "[REDACTED]") // true
func (options Options) String() string {
	return fmt.Sprintf("%+v", options.redact())
}

// GoString supplies Go-syntax formatting for %#v with the same password
// redaction as String. This protects the options record, not provider errors,
// native SMTP clients, or arbitrary message contents.
//
// Example:
//
//	options := smtpmail.Options{
//		Password: "secret",
//	}
//	text := fmt.Sprintf("%#v", options)
//	_ = strings.Contains(text, "[REDACTED]") // true
func (options Options) GoString() string {
	return fmt.Sprintf("%#v", options.redact())
}

// LogValue implements [slog.LogValuer] as a redacted string, preventing a
// structured logger from serializing the raw password. Username and other
// non-secret fields remain visible, as with String.
//
// Example:
//
//	options := smtpmail.Options{
//		Password: "secret",
//	}
//	value := options.LogValue()
//	_ = strings.Contains(value.String(), "[REDACTED]") // true
func (options Options) LogValue() slog.Value {
	return slog.StringValue(options.String())
}
