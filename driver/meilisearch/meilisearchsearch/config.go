package meilisearchsearch

import (
	"fmt"
	"log/slog"
)

// Options configures [New] and [NewFrom]. Every field is optional. When a
// constructor receives several literals, each non-zero field of a later one
// replaces the earlier value (see [options.Merge]). The server URL remains
// positional. Formatting an Options value never reveals a nonempty API key.
//
// Example:
//
//	driver, err := meilisearchsearch.New("http://localhost:7700", {
//		APIKey:      os.Getenv("MEILI_MASTER_KEY"),
//		IndexPrefix: "shop_",
//	})
//	if err != nil {
//		return err
//	}
//	return driver.Start(ctx)
type Options struct {
	// APIKey authenticates every request as a bearer token: the master key or
	// a key allowed to manage indexes, documents, settings, and tasks. Leave
	// it empty, the default, for a server started without a master key and no
	// authentication is sent. It is never printed by [Options.String],
	// [Options.GoString], or [Options.LogValue].
	APIKey string

	// IndexPrefix is prepended to every index name to form the Meilisearch
	// index uid, so several applications or environments can share a server.
	// It holds at most 100 bytes of A-Z, a-z, 0-9, _, and -, the characters
	// a uid allows; other values make the constructor fail. The default,
	// empty, uses the index name as the uid.
	IndexPrefix string
}

// redacted replaces a non-empty API key when a [Options] is formatted.
const redacted = "[REDACTED]"

// plainOptions has the fields of [Options] but none of its methods, so
// formatting it cannot call [Options.String] again.
type plainOptions Options

// redact returns a copy of settings whose APIKey is replaced by a placeholder
// when it is set.
func (settings Options) redact() plainOptions {
	if settings.APIKey != "" {
		settings.APIKey = redacted
	}

	return plainOptions(settings)
}

// String formats settings with APIKey replaced by "[REDACTED]" when set, so %v
// and %+v never print the secret.
//
// Example:
//
//	settings := meilisearchsearch.Options{
//		APIKey: "test-key",
//	}
//	fmt.Println(settings.String())
func (settings Options) String() string {
	return fmt.Sprintf("%+v", settings.redact())
}

// GoString formats settings like [Options.String] for %#v.
// The returned diagnostic text is not constructor input or serialized settings.
//
// Example:
//
//	settings := meilisearchsearch.Options{
//		APIKey: "test-key",
//	}
//	fmt.Println(settings.GoString())
func (settings Options) GoString() string {
	return fmt.Sprintf("%#v", settings.redact())
}

// LogValue implements [slog.LogValuer] with the redacted form of settings.
// The API key remains available as a field but is never emitted by this method.
//
// Example:
//
//	settings := meilisearchsearch.Options{
//		APIKey: "test-key",
//	}
//	fmt.Println(settings.LogValue().String())
func (settings Options) LogValue() slog.Value {
	return slog.StringValue(settings.String())
}
