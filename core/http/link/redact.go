package link

import (
	"fmt"
	"log/slog"
)

// redactedOptions is the diagnostic projection of [Options]. It omits the cache
// and event services. Origin and ignored query names remain visible;
// applications must keep those configuration values free of credentials.
type redactedOptions struct {
	// Origin retains the configured application origin in diagnostic output.
	Origin string
	// IgnoreQuery lists the query names excluded from signature calculation.
	IgnoreQuery []string
}

// redact returns config in its printable form without service pointers.
func (config Options) redact() redactedOptions {
	return redactedOptions{
		Origin:      config.Origin,
		IgnoreQuery: config.IgnoreQuery,
	}
}

// String formats the options without service pointers, so %v and %+v never print
// them. It does not sanitize Origin or query-name strings.
//
// Example:
//
//	record := link.Options{
//		Origin: "https://app.example.com",
//	}
//	text := record.String()
//	_ = text // includes Origin and IgnoreQuery, never the live services
func (config Options) String() string {
	return fmt.Sprintf("%+v", config.redact())
}

// GoString formats the options like [Options.String] for %#v.
// Origin and query names remain diagnostic configuration, not secret values.
//
// Example:
//
//	text := fmt.Sprintf("%#v", link.Options{
//		Origin: "https://app.example.com",
//	})
//	_ = text // service pointers are omitted
func (config Options) GoString() string {
	return fmt.Sprintf("%#v", config.redact())
}

// LogValue implements [slog.LogValuer] with the printable form of the options.
// Services are omitted; supply a non-secret Origin.
//
// Example:
//
//	logger.InfoContext(ctx, "link settings", "settings", link.Options{
//		Origin: "https://app.example.com",
//	})
func (config Options) LogValue() slog.Value {
	return slog.StringValue(config.String())
}
