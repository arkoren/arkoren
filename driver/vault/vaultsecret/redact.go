package vaultsecret

import (
	"fmt"
	"log/slog"
)

// redacted replaces non-empty secrets when a [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings in which each secret field (Token) that is
// set is replaced by a placeholder. Empty secrets stay empty.
func (settings Options) redact() plainOptions {
	if settings.Token != "" {
		settings.Token = redacted
	}

	return plainOptions(settings)
}

// String formats settings with its secrets replaced by "[REDACTED]" when set,
// so %v and %+v never print Token. Native Auth and Address formatting remains
// caller-owned, as documented on Options; this is not recursive sanitization.
//
// Example:
//
//	record := vaultsecret.Options{
//		Mount: "application",
//		Token: token,
//	}
//	diagnostic := record.String()
//	_ = diagnostic
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// It masks Token without copying or modifying a shared native Auth method.
//
// Example:
//
//	diagnostic := fmt.Sprintf("%#v", vaultsecret.Options{
//		Token: token,
//	})
//	_ = diagnostic
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// Only the static Token field is automatically masked; keep other fields safe.
//
// Example:
//
//	slog.Info("Vault options", "options", vaultsecret.Options{
//		Token: token,
//	})
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
